// OpenSearch `_cat` output helpers: byte strings, shard badges and the colour
// each shard state gets. Pure, so the cluster view keeps only the markup.

export const parseBytesString = (val: unknown): number => {
  if (typeof val === 'number') return val;
  if (!val || typeof val !== 'string') return 0;
  const s = val.trim().toLowerCase();
  const num = parseFloat(s);
  if (isNaN(num)) return 0;
  if (s.endsWith('tb') || s.endsWith('t')) return num * 1024 ** 4;
  if (s.endsWith('gb') || s.endsWith('g')) return num * 1024 ** 3;
  if (s.endsWith('mb') || s.endsWith('m')) return num * 1024 ** 2;
  if (s.endsWith('kb') || s.endsWith('k')) return num * 1024;
  return num;
};

interface ShardLike {
  state?: string;
  shard?: number | string | null;
  prirep?: string;
  type?: string;
}

const shardState = (shard: ShardLike) => (shard.state || '').toUpperCase();
const isPrimary = (shard: ShardLike) => shard.prirep === 'p' || shard.type === 'Primary';

export const shardBadgeLabel = (shard: ShardLike): string => {
  const state = shardState(shard);
  const num = shard.shard !== undefined && shard.shard !== null ? shard.shard : '';
  if (state === 'INITIALIZING') return `I${num}`;
  if (state === 'RELOCATING') return `M${num}`;
  if (state === 'UNASSIGNED') return `U${num}`;
  if (isPrimary(shard)) return `P${num}`;
  if (shard.prirep === 'r' || shard.type === 'Replica') return `R${num}`;
  return `S${num}`;
};

// Three variants per state: normal, hover-highlighted (ring for the tooltip) and
// dimmed when another shard is hovered.
export const shardColorClass = (shard: ShardLike, highlighted = false, dimmed = false): string => {
  const state = shardState(shard);
  const variants = (normal: string, ring: string, faded: string) => (highlighted ? ring : dimmed ? faded : normal);

  if (state === 'INITIALIZING') {
    return variants(
      'bg-[#3b2a12] border border-[#784e1b] text-amber-300 animate-pulse',
      'bg-amber-500 text-slate-950 ring-amber-400/50',
      'bg-[#3b2a12]/25 border border-[#784e1b]/20 text-amber-300/30',
    );
  }
  if (state === 'RELOCATING') {
    return variants(
      'bg-[#2e153b] border border-[#6b258a] text-purple-300 animate-pulse',
      'bg-purple-500 text-white ring-purple-400/50',
      'bg-[#2e153b]/25 border border-[#6b258a]/20 text-purple-300/30',
    );
  }
  if (state === 'UNASSIGNED') {
    return variants(
      'bg-[#3b1219] border border-[#822735] text-[#f87171]',
      'bg-red-500 text-white ring-red-400/50',
      'bg-[#3b1219]/25 border border-[#822735]/20 text-[#f87171]/30',
    );
  }
  if (isPrimary(shard)) {
    return variants(
      'bg-[#0f3d28] border border-[#1c6b47] text-[#4ade80]',
      'bg-[#10b981] text-white ring-emerald-500/40',
      'bg-[#0f3d28]/25 border border-[#1c6b47]/20 text-[#4ade80]/30',
    );
  }
  return variants(
    'bg-[#132c4a] border border-[#1e4976] text-[#60a5fa]',
    'bg-[#3b82f6] text-white ring-blue-500/40',
    'bg-[#132c4a]/25 border border-[#1e4976]/20 text-[#60a5fa]/30',
  );
};
