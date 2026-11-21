import { describe, expect, it } from "vitest";
import { extensionOf, fileNameFromUrl, hostOf, isValidUrl, normalizeUrl, parseUrls } from "./url";
import { badgeLabel, baseName, categoryColor, categoryFor, joinPath } from "./category";

describe("url validation", () => {
  it("accepts only http and https", () => {
    expect(isValidUrl("https://example.com/a.zip")).toBe(true);
    expect(isValidUrl("HTTP://example.com/a.zip")).toBe(true);
    expect(isValidUrl("  https://example.com/a.zip  ")).toBe(true);
    expect(isValidUrl("ftp://example.com/a.zip")).toBe(false);
    expect(isValidUrl("javascript:alert(1)")).toBe(false);
    expect(isValidUrl("file:///etc/passwd")).toBe(false);
    expect(isValidUrl("not a url")).toBe(false);
    expect(isValidUrl("")).toBe(false);
    expect(normalizeUrl("HTTPS://Example.com/x")).toBe("https://example.com/x");
  });

  it("parses multiple lines and removes duplicates", () => {
    const text = "https://a.test/1.zip\r\n\nnope\nhttps://a.test/1.zip\n  https://b.test/2.iso \njavascript:void(0)";
    expect(parseUrls(text)).toEqual(["https://a.test/1.zip", "https://b.test/2.iso"]);
    expect(parseUrls("")).toEqual([]);
  });

  it("extracts host, file name and extension", () => {
    expect(hostOf("https://cdn.test:8080/a")).toBe("cdn.test:8080");
    expect(hostOf("garbage")).toBe("");
    expect(fileNameFromUrl("https://x.test/dir/my%20file.zip?x=1")).toBe("my file.zip");
    expect(fileNameFromUrl("https://x.test/")).toBe("");
    expect(fileNameFromUrl("garbage")).toBe("");
    expect(extensionOf("a.TAR.GZ")).toBe("gz");
    expect(extensionOf(".hidden")).toBe("");
    expect(extensionOf("trailing.")).toBe("");
  });
});

describe("categories", () => {
  it("maps extensions like the engine", () => {
    expect(categoryFor("movie.MKV")).toBe("Video");
    expect(categoryFor("song.opus")).toBe("Music");
    expect(categoryFor("doc.pdf")).toBe("Documents");
    expect(categoryFor("a.7z")).toBe("Archives");
    expect(categoryFor("setup.exe")).toBe("Programs");
    expect(categoryFor("page.html")).toBe("Other");
  });

  it("builds labels, colors and paths", () => {
    expect(badgeLabel("ubuntu.iso")).toBe("ISO");
    expect(badgeLabel("archive.appimage")).toBe("APPI");
    expect(badgeLabel("noext")).toBe("FILE");
    expect(categoryColor("Video")).toBe("var(--cat-video)");
    expect(categoryColor("")).toBe("var(--cat-other)");
    expect(joinPath("C:\\Users\\a", "Video")).toBe("C:\\Users\\a\\Video");
    expect(joinPath("/home/a/", "Video")).toBe("/home/a/Video");
    expect(joinPath("/home/a", "Video")).toBe("/home/a/Video");
    expect(joinPath("", "Video")).toBe("Video");
    expect(baseName("C:\\Users\\a\\Downloads")).toBe("Downloads");
    expect(baseName("/home/a/")).toBe("a");
    expect(baseName("")).toBe("");
  });
});
