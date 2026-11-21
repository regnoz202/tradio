package engine

import (
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFileNameFromDisposition(t *testing.T) {
	cases := []struct {
		name, header, want string
	}{
		{"extended utf8", `attachment; filename*=UTF-8''na%C3%AFve%20file.txt`, "naïve file.txt"},
		{"quoted", `attachment; filename="report 2026.pdf"`, "report 2026.pdf"},
		{"unquoted", `attachment; filename=archive.zip`, "archive.zip"},
		{"extended wins", `attachment; filename="plain.txt"; filename*=UTF-8''fancy%E2%9C%93.txt`, "fancy✓.txt"},
		{"extended first", `attachment; filename*=UTF-8''first.txt; filename="second.txt"`, "first.txt"},
		{"invalid encoding falls back", `attachment; filename*=UTF-8''bad%ZZname.txt; filename="fallback.txt"`, "fallback.txt"},
		{"invalid utf8 falls back", `attachment; filename*=UTF-8''%FF%FE.txt; filename="fallback.txt"`, "fallback.txt"},
		{"unknown charset falls back", `attachment; filename*=KOI8-R''x.txt; filename="fallback.txt"`, "fallback.txt"},
		{"latin1", `attachment; filename*=iso-8859-1''caf%E9.txt`, "café.txt"},
		{"traversal", `attachment; filename="../../evil.exe"`, "evil.exe"},
		{"windows traversal", `attachment; filename="..\\..\\evil.exe"`, "evil.exe"},
		{"escaped quote", `attachment; filename="a\"b.txt"`, `a"b.txt`},
		{"semicolon in quotes", `attachment; filename="a;b.txt"`, "a;b.txt"},
		{"missing", `inline`, ""},
		{"empty", ``, ""},
		{"dot only", `attachment; filename=".."`, ""},
		{"extended missing quote", `attachment; filename*=UTF-8name.txt; filename=ok.txt`, "ok.txt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileNameFromDisposition(tc.header); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveFileName(t *testing.T) {
	mustURL := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	cases := []struct {
		name, disposition, url, contentType, want string
	}{
		{"disposition first", `attachment; filename="a.zip"`, "https://x.test/b.iso", "", "a.zip"},
		{"url path decoded", "", "https://x.test/dir/my%20file.iso?token=abc", "", "my file.iso"},
		{"fallback name", "", "https://x.test/", "", "download"},
		{"extension from type", "", "https://x.test/get", "application/zip", "get.zip"},
		{"extension with params", "", "https://x.test/get", "application/pdf; charset=binary", "get.pdf"},
		{"no extension unknown type", "", "https://x.test/get", "application/x-unknown", "get"},
		{"keeps existing extension", "", "https://x.test/file.bin", "application/zip", "file.bin"},
		{"fallback plus type", "", "https://x.test/", "video/mp4", "download.mp4"},
		{"bad type", "", "https://x.test/get", ";;;", "get"},
		{"nil url", "", "", "", "download"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var u *url.URL
			if tc.url != "" {
				u = mustURL(tc.url)
			}
			if got := ResolveFileName(tc.disposition, u, tc.contentType); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSanitizeFileName(t *testing.T) {
	long := strings.Repeat("é", 150) + ".tar"
	cases := []struct {
		name, in, want string
	}{
		{"reserved", "con.txt", "_con.txt"},
		{"reserved upper", "LPT1", "_LPT1"},
		{"reserved multi dot", "nul.tar.gz", "_nul.tar.gz"},
		{"reserved with space", "aux .txt", "_aux .txt"},
		{"not reserved", "console.txt", "console.txt"},
		{"illegal chars", `a<b>c:d"e/f\g|h?i*j.txt`, "a_b_c_d_e_f_g_h_i_j.txt"},
		{"control chars", "a\x00b\x1fc\x7f.txt", "a_b_c_.txt"},
		{"trailing dots and spaces", "name. . .", "name"},
		{"leading spaces", "   name.txt", "name.txt"},
		{"empty", "", "download"},
		{"only dots", "...", "download"},
		{"invalid utf8", "a\xffb.txt", "a_b.txt"},
		{"long keeps extension", long, strings.Repeat("é", 98) + ".tar"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeFileName(tc.in)
			if got != tc.want {
				t.Fatalf("got %q (%d bytes), want %q", got, len(got), tc.want)
			}
		})
	}
}

func TestSanitizeLongNameWithoutExtension(t *testing.T) {
	got := SanitizeFileName(strings.Repeat("ab", 150))
	if len(got) != maxFileNameBytes {
		t.Fatalf("length %d", len(got))
	}
	got = SanitizeFileName("x." + strings.Repeat("y", 300))
	if len(got) > maxFileNameBytes || !utf8.ValidString(got) {
		t.Fatalf("bad result %q", got)
	}
	got = SanitizeFileName("." + strings.Repeat(" ", 300) + "x")
	if got == "" {
		t.Fatal("empty result")
	}
}

func FuzzSanitizeFileName(f *testing.F) {
	for _, seed := range []string{"", "con", "a/b", "..", "é", strings.Repeat("ü", 120) + ".txt", "nul.txt", "\x00"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out := SanitizeFileName(in)
		if out == "" {
			t.Fatal("empty output")
		}
		if !utf8.ValidString(out) {
			t.Fatalf("invalid utf8 %q", out)
		}
		if len(out) > maxFileNameBytes {
			t.Fatalf("too long: %d", len(out))
		}
		if strings.ContainsAny(out, `<>:"/\|?*`) {
			t.Fatalf("forbidden character in %q", out)
		}
		for _, r := range out {
			if r < 0x20 || r == 0x7f {
				t.Fatalf("control character in %q", out)
			}
		}
		if isReservedName(out) {
			t.Fatalf("reserved name %q", out)
		}
		if strings.HasSuffix(out, ".") || strings.HasSuffix(out, " ") || strings.HasPrefix(out, " ") {
			t.Fatalf("untrimmed %q", out)
		}
	})
}

func TestUniqueFileName(t *testing.T) {
	taken := map[string]bool{"file.zip": true, "file (1).zip": true, "a.tar.gz": true, "noext": true}
	check := func(n string) bool { return taken[n] }
	cases := map[string]string{
		"file.zip":  "file (2).zip",
		"a.tar.gz":  "a (1).tar.gz",
		"noext":     "noext (1)",
		"other.txt": "other.txt",
	}
	for in, want := range cases {
		if got := UniqueFileName(in, check); got != want {
			t.Fatalf("%s: got %q want %q", in, got, want)
		}
	}
	if base, ext := splitExtension(".hidden"); base != ".hidden" || ext != "" {
		t.Fatalf("hidden split %q %q", base, ext)
	}
}

func TestCategoryFor(t *testing.T) {
	cases := map[string]Category{
		"movie.MKV": CategoryVideo, "song.flac": CategoryMusic, "doc.PDF": CategoryDocuments,
		"a.tar.zst": CategoryArchives, "setup.AppImage": CategoryPrograms, "x.bin": CategoryOther, "noext": CategoryOther,
	}
	for name, want := range cases {
		if got := CategoryFor(name); got != want {
			t.Fatalf("%s: got %s want %s", name, got, want)
		}
	}
	if c, ok := ParseCategory("video"); !ok || c != CategoryVideo {
		t.Fatal("parse category")
	}
	if _, ok := ParseCategory("nope"); ok {
		t.Fatal("unknown category parsed")
	}
	if !IsKnownDownloadExtension("a.zip") || IsKnownDownloadExtension("a.html") {
		t.Fatal("known extension check")
	}
}
