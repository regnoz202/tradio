import type { Download, Segment } from "../types";

export type BlockState = "downloaded" | "writing" | "pending";

export const mapBlocks = 240;

function overlap(aStart: number, aEnd: number, bStart: number, bEnd: number): number {
  return Math.max(0, Math.min(aEnd, bEnd) - Math.max(aStart, bStart));
}

function segmentsFor(d: Download): Segment[] {
  if (d.segments.length > 0) {
    return d.segments;
  }
  if (d.size > 0) {
    const current = d.status === "completed" ? d.size : d.downloaded;
    return [{ start: 0, current, end: d.size, state: d.status === "downloading" ? "active" : "waiting", speed: 0, retryInSeconds: 0 }];
  }
  return [];
}

export function blockStates(d: Download, blocks = mapBlocks): BlockState[] {
  if (d.size <= 0) {
    return Array.from({ length: blocks }, () => (d.status === "completed" ? "downloaded" : "pending"));
  }
  const segments = segmentsFor(d);
  const blockSize = d.size / blocks;
  const states: BlockState[] = [];
  for (let i = 0; i < blocks; i++) {
    const start = i * blockSize;
    const end = i === blocks - 1 ? d.size : (i + 1) * blockSize;
    states.push(stateOfBlock(segments, start, end, d.status === "completed"));
  }
  return states;
}

function stateOfBlock(segments: Segment[], start: number, end: number, completed: boolean): BlockState {
  if (completed) {
    return "downloaded";
  }
  let done = 0;
  let writing = false;
  for (const s of segments) {
    done += overlap(start, end, s.start, s.current);
    if (s.state === "active" && s.current >= start && s.current < end && s.current < s.end) {
      writing = true;
    }
  }
  if (writing) {
    return "writing";
  }
  return done >= end - start - 0.5 ? "downloaded" : "pending";
}

export function blockSizeBytes(size: number, blocks = mapBlocks): number {
  return size > 0 ? size / blocks : 0;
}
