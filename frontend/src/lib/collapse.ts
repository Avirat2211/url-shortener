export interface Cell {
  from: string;
  to: string;
  /** Index of `to` in the target string, or -1 when `to` is empty. */
  toIndex: number;
}

/**
 * Pairs the characters of two strings so one can visibly turn into the other.
 * A shared prefix stays in place. After it, the shorter string's characters are
 * spread evenly across the longer one's, and unpaired cells have "" on one side.
 */
export function pairCharacters(from: string, to: string): Cell[] {
  let prefix = 0;
  while (prefix < from.length && prefix < to.length && from[prefix] === to[prefix]) {
    prefix++;
  }
  const a = from.slice(prefix);
  const b = to.slice(prefix);
  const total = Math.max(a.length, b.length);

  const spread = (s: string): string[] => {
    const slots = new Array<string>(total).fill("");
    for (let i = 0; i < s.length; i++) {
      slots[Math.floor((i * total) / s.length)] = s[i];
    }
    return slots;
  };
  const left = spread(a);
  const right = spread(b);

  const cells: Cell[] = Array.from(from.slice(0, prefix), (c, i) => ({
    from: c,
    to: c,
    toIndex: i,
  }));
  let next = prefix;
  for (let i = 0; i < total; i++) {
    cells.push({ from: left[i], to: right[i], toIndex: right[i] ? next++ : -1 });
  }
  return cells;
}
