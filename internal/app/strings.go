package app

type NativeText struct {
	ShowTradio       string
	AddURL           string
	PauseAll         string
	ResumeAll        string
	Quit             string
	DownloadFinished string
	DownloadFailed   string
	ClipboardTitle   string
	ClipboardBody    string
	TooltipIdle      string
	TooltipActive    string
	ChooseFolder     string
}

var nativeTexts = map[string]NativeText{
	"en": {
		ShowTradio: "Show Tradio", AddURL: "Add URL…", PauseAll: "Pause all", ResumeAll: "Resume all",
		Quit: "Quit", DownloadFinished: "Download finished", DownloadFailed: "Download failed",
		ClipboardTitle: "Download link copied", ClipboardBody: "Open Tradio to download %s.",
		TooltipIdle: "Tradio — no active downloads", TooltipActive: "Tradio — %s, %d active",
		ChooseFolder: "Choose download folder",
	},
	"id": {
		ShowTradio: "Tampilkan Tradio", AddURL: "Tambah URL…", PauseAll: "Jeda semua", ResumeAll: "Lanjutkan semua",
		Quit: "Keluar", DownloadFinished: "Unduhan selesai", DownloadFailed: "Unduhan gagal",
		ClipboardTitle: "Tautan unduhan disalin", ClipboardBody: "Buka Tradio untuk mengunduh %s.",
		TooltipIdle: "Tradio — tidak ada unduhan aktif", TooltipActive: "Tradio — %s, %d aktif",
		ChooseFolder: "Pilih folder unduhan",
	},
}

func TextFor(language string) NativeText {
	if t, ok := nativeTexts[language]; ok {
		return t
	}
	return nativeTexts["en"]
}
