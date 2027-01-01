package repository

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/logger"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Runs only with the CI PostgreSQL service (HCP_AUDIT_POSTGRES=1 and the
// HCP_AUDIT_POSTGRES_* variables). Uses its own database so the shared CI
// database is never mutated.
func setupIpamRepoDB(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	if os.Getenv("HCP_AUDIT_POSTGRES") != "1" {
		t.Skip("isolated PostgreSQL test not enabled")
	}
	port, err := strconv.Atoi(os.Getenv("HCP_AUDIT_POSTGRES_PORT"))
	if err != nil {
		t.Fatalf("HCP_AUDIT_POSTGRES_PORT: %v", err)
	}
	logger.InitLogger(t.TempDir())

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)

	cfg := &config.Config{DB: config.DBConfig{
		Host:     "127.0.0.1",
		Port:     port,
		User:     os.Getenv("HCP_AUDIT_POSTGRES_USER"),
		Password: os.Getenv("HCP_AUDIT_POSTGRES_PASSWORD"),
		Database: "hcp_repository_test_ipam",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}
	return pool, ctx
}

// The only subnet uniqueness rule the schema enforces is an exact CIDR match;
// overlapping prefixes are separate subnets and the repo accepts them. Address
// writes are an upsert, and the scan path must not downgrade a manually
// allocated address back to 'discovered'.
func TestIpamRepositorySubnetAndAddressRules(t *testing.T) {
	pool, ctx := setupIpamRepoDB(t)
	repo := NewIpamRepository()

	const (
		subnetID = "repo-test-subnet"
		cidr     = "198.51.100.0/24"
		address  = "198.51.100.10"
	)
	if _, err := pool.Exec(ctx, `DELETE FROM ipam_subnets WHERE cidr LIKE '198.51.100.%'`); err != nil {
		t.Fatalf("pre-cleanup: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM ipam_subnets WHERE id = $1 OR cidr LIKE '198.51.100.%'`, subnetID)
	})

	if err := repo.CreateSubnet(ctx, &domain.IpamSubnet{
		ID: subnetID, Name: "repo-test", CIDR: cidr, IPVersion: "ipv4",
		Gateway: "198.51.100.1", ScanInterval: "6h",
	}); err != nil {
		t.Fatalf("CreateSubnet: %v", err)
	}

	if err := repo.CreateSubnet(ctx, &domain.IpamSubnet{
		ID: "repo-test-subnet-dup", Name: "dup", CIDR: cidr, IPVersion: "ipv4",
	}); err == nil {
		t.Fatal("duplicate CIDR was accepted")
	}

	if err := repo.CreateSubnet(ctx, &domain.IpamSubnet{
		ID: "repo-test-subnet-overlap", Name: "overlap", CIDR: "198.51.100.0/25", IPVersion: "ipv4",
	}); err != nil {
		t.Fatalf("overlapping CIDR rejected: %v", err)
	}

	got, err := repo.GetSubnetByCIDR(ctx, cidr)
	if err != nil {
		t.Fatalf("GetSubnetByCIDR: %v", err)
	}
	if got.ID != subnetID || got.Gateway != "198.51.100.1" || got.ScanInterval != "6h" {
		t.Fatalf("GetSubnetByCIDR returned %+v", got)
	}

	record := &domain.IpamAddress{
		ID: "repo-test-addr", SubnetID: subnetID, IPAddress: address,
		Status: "active", Hostname: "repo-test-host",
	}
	if err := repo.UpsertAddress(ctx, record); err != nil {
		t.Fatalf("UpsertAddress: %v", err)
	}
	stored, err := repo.GetAddressByIP(ctx, subnetID, address)
	if err != nil {
		t.Fatalf("GetAddressByIP: %v", err)
	}
	if stored.Status != "active" || stored.Hostname != "repo-test-host" {
		t.Fatalf("GetAddressByIP returned %+v", stored)
	}

	// A discovery scan presenting the same IP must not clear the allocation.
	record.Status = "discovered"
	record.Hostname = ""
	if err := repo.UpsertAddress(ctx, record); err != nil {
		t.Fatalf("UpsertAddress (discovered): %v", err)
	}
	stored, err = repo.GetAddressByIP(ctx, subnetID, address)
	if err != nil {
		t.Fatalf("GetAddressByIP after upsert: %v", err)
	}
	if stored.Status != "active" || stored.Hostname != "repo-test-host" {
		t.Fatalf("discovery upsert overwrote the allocation: %+v", stored)
	}

	if err := repo.DeleteSubnet(ctx, subnetID); err != nil {
		t.Fatalf("DeleteSubnet: %v", err)
	}
	if _, err := repo.GetSubnetByID(ctx, subnetID); err == nil {
		t.Fatal("GetSubnetByID returned a deleted subnet")
	}
	if _, err := repo.GetAddressByIP(ctx, subnetID, address); err == nil {
		t.Fatal("address survived subnet deletion, cascade missing")
	}
}
