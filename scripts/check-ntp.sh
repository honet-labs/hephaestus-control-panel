#!/usr/bin/env bash
# Check whether host clock is synchronized with NTP before install/update.
# Prints warnings and optional fix commands; never fails the caller.
# Usage: check-ntp.sh [--hint]
# Exit code: 0 always (callers source .env after).

GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
RED='\033[0;31m'
NC='\033[0m'

HINT_ONLY="no"
[ "$1" = "--hint" ] && HINT_ONLY="yes"

echo -e "${CYAN}[*] Checking time synchronization (NTP / systemd-timesyncd / chrony)...${NC}"

# systemd-timesyncd / timedatectl
if command -v timedatectl &> /dev/null; then
    NTP_SYNC=$(timedatectl show --property=NTPSynchronized --value 2>/dev/null || true)
    NTP_ENABLED=$(timedatectl show --property=NTP --value 2>/dev/null || true)
    if [ "$NTP_SYNC" = "yes" ]; then
        echo -e "${GREEN}[OK] System clock is synchronized via NTP.${NC}"
        exit 0
    fi
    if [ "$NTP_ENABLED" = "yes" ]; then
        echo -e "${YELLOW}[WARN] NTP is enabled but clock is not yet synchronized.${NC}"
    else
        echo -e "${YELLOW}[WARN] System clock is NOT synchronized with NTP (NTP disabled).${NC}"
    fi
else
    echo -e "${YELLOW}[WARN] timedatectl not available; cannot verify NTP status.${NC}"
fi

# Check active NTP daemon
if systemctl is-active --quiet systemd-timesyncd 2>/dev/null || systemctl is-active --quiet chronyd 2>/dev/null || systemctl is-active --quiet ntpd 2>/dev/null; then
    echo -e "${GREEN}[OK] NTP daemon is active.${NC}"
else
    echo -e "${YELLOW}[WARN] No active NTP daemon (systemd-timesyncd/chronyd/ntpd) detected.${NC}"
fi

if [ "$HINT_ONLY" != "yes" ]; then
    echo -e "${YELLOW}TLS certificates and container builds need an accurate clock.${NC}"
    echo -e "${CYAN}To enable NTP:${NC}"
    echo -e "  sudo timedatectl set-ntp true"
    echo -e "  # or: sudo apt install systemd-timesyncd && sudo systemctl enable --now systemd-timesyncd"
    echo -e "  # or: sudo apt install chrony && sudo systemctl enable --now chrony"
fi
exit 0
