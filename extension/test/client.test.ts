import { describe, expect, it, vi } from "vitest";
import { TradioClient } from "../src/client";
import type { FetchLike } from "../src/client";

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function fakeTradio(port: number, token: string, onPost?: (init?: RequestInit) => Response): FetchLike & { calls: string[] } {
  const calls: string[] = [];
  const fn = vi.fn(async (input: string, init?: RequestInit) => {
    calls.push(input);
    const url = new URL(input);
    if (Number(url.port) !== port) {
      throw new TypeError("connection refused");
    }
    if (url.pathname === "/v1/ping") {
      const auth = (init?.headers as Record<string, string> | undefined)?.Authorization;
      return json({ app: "tradio", version: "1.0.0", paired: auth === `Bearer ${token}` });
    }
    return onPost ? onPost(init) : json({ id: "new" }, 201);
  }) as unknown as FetchLike & { calls: string[] };
  fn.calls = calls;
  return fn;
}

describe("port discovery", () => {
  it("finds the first port that answers and remembers it", async () => {
    const fetch = fakeTradio(41736, "tok");
    let now = 0;
    const client = new TradioClient(fetch, () => now);
    const result = await client.ping("tok");
    expect(result).toEqual({ state: "connected", port: 41736, version: "1.0.0" });
    expect(fetch.calls.map((u) => new URL(u).port)).toEqual(["41733", "41734", "41735", "41736"]);
    fetch.calls.length = 0;
    await client.ping("tok");
    expect(fetch.calls).toHaveLength(0);
    now += 30_001;
    await client.ping("tok");
    expect(new URL(fetch.calls[0]).port).toBe("41736");
  });

  it("reports not running and not paired", async () => {
    const offline = new TradioClient(vi.fn(async () => { throw new TypeError("refused"); }) as unknown as FetchLike);
    expect((await offline.ping("tok")).state).toBe("not-running");
    const wrongToken = new TradioClient(fakeTradio(41733, "right"));
    expect((await wrongToken.ping("wrong")).state).toBe("not-paired");
    const other = new TradioClient(vi.fn(async () => json({ app: "other" })) as unknown as FetchLike);
    expect((await other.ping("tok")).state).toBe("not-running");
    const failing = new TradioClient(vi.fn(async () => json({}, 500)) as unknown as FetchLike);
    expect((await failing.ping("tok")).state).toBe("not-running");
  });

  it("uses a remembered port first", async () => {
    const fetch = fakeTradio(41742, "tok");
    const client = new TradioClient(fetch);
    client.rememberPort(41742);
    await client.ping("");
    expect(fetch.calls).toHaveLength(1);
  });
});

describe("send", () => {
  const body = { url: "https://x.test/a.zip", referrer: "", cookies: "a=b", userAgent: "UA", fileName: "a.zip", fileSize: 0 };

  it("posts the download with the token", async () => {
    let seen: RequestInit | undefined;
    const client = new TradioClient(fakeTradio(41733, "tok", (init) => { seen = init; return json({ id: "abc" }, 201); }));
    expect(await client.send("tok", body)).toBe("abc");
    expect((seen?.headers as Record<string, string>).Authorization).toBe("Bearer tok");
    expect(JSON.parse(String(seen?.body))).toEqual(body);
  });

  it("fails when Tradio is unavailable or rejects", async () => {
    await expect(new TradioClient(fakeTradio(41733, "tok")).send("bad", body)).rejects.toThrow("not-paired");
    const rejecting = new TradioClient(fakeTradio(41733, "tok", () => json({ error: "x" }, 400)));
    await expect(rejecting.send("tok", body)).rejects.toThrow("status 400");
    const noId = new TradioClient(fakeTradio(41733, "tok", () => json({}, 201)));
    expect(await noId.send("tok", body)).toBe("");
  });
});
