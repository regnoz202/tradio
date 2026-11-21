import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import SegmentBar from "./SegmentBar.vue";
import StatusBadge from "./StatusBadge.vue";
import type { Segment, Status } from "../types";
import { setLocale } from "../i18n/useI18n";

function segment(start: number, current: number, end: number): Segment {
  return { start, current, end, state: "active", speed: 0, retryInSeconds: 0 };
}

describe("SegmentBar", () => {
  it("renders one track per segment with proportional widths", () => {
    const wrapper = mount(SegmentBar, {
      props: { segments: [segment(0, 50, 100), segment(100, 100, 200), segment(200, 300, 300)], status: "downloading", size: 300, downloaded: 150 },
    });
    const fills = wrapper.findAll(".fill").map((f) => f.attributes("style"));
    expect(fills).toEqual(["width: 50%;", "width: 0%;", "width: 100%;"]);
    expect(wrapper.find(".segment-bar").attributes("data-tone")).toBe("downloading");
  });

  it("falls back to a single bar for many or no segments", () => {
    const many = Array.from({ length: 20 }, (_, i) => segment(i * 10, i * 10 + 5, i * 10 + 10));
    const wrapper = mount(SegmentBar, { props: { segments: many, status: "paused", size: 200, downloaded: 100 } });
    expect(wrapper.findAll(".fill")).toHaveLength(1);
    expect(wrapper.find(".fill").attributes("style")).toBe("width: 50%;");
    const done = mount(SegmentBar, { props: { segments: [], status: "completed", size: -1, downloaded: 0 } });
    expect(done.find(".fill").attributes("style")).toBe("width: 100%;");
    const probing = mount(SegmentBar, { props: { segments: [], status: "probing", size: -1, downloaded: 0 } });
    expect(probing.find(".segment-bar").attributes("data-tone")).toBe("downloading");
  });
});

describe("StatusBadge", () => {
  const cases: [Status, string, string][] = [
    ["queued", "Queued", "queued"],
    ["probing", "Checking", "downloading"],
    ["downloading", "Downloading", "downloading"],
    ["paused", "Paused", "paused"],
    ["completed", "Completed", "completed"],
    ["failed", "Failed", "failed"],
    ["canceled", "Canceled", "queued"],
  ];
  it.each(cases)("shows %s", (status, label, tone) => {
    setLocale("en");
    const wrapper = mount(StatusBadge, { props: { status } });
    expect(wrapper.text()).toBe(label);
    expect(wrapper.attributes("data-tone")).toBe(tone);
  });

  it("translates labels", () => {
    setLocale("id");
    expect(mount(StatusBadge, { props: { status: "paused" } }).text()).toBe("Dijeda");
    setLocale("en");
  });
});
