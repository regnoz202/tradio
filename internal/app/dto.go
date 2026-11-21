package app

import (
	"net/url"
	"path"
	"time"

	"github.com/regnoz202/tradio/engine"
)

type SegmentDTO struct {
	Start          int64   `json:"start"`
	Current        int64   `json:"current"`
	End            int64   `json:"end"`
	State          string  `json:"state"`
	Speed          float64 `json:"speed"`
	RetryInSeconds float64 `json:"retryInSeconds"`
}

type DownloadDTO struct {
	ID                 string       `json:"id"`
	URL                string       `json:"url"`
	DisplayURL         string       `json:"displayUrl"`
	FileName           string       `json:"fileName"`
	Directory          string       `json:"directory"`
	Category           string       `json:"category"`
	Status             string       `json:"status"`
	Size               int64        `json:"size"`
	Downloaded         int64        `json:"downloaded"`
	Speed              float64      `json:"speed"`
	EtaSeconds         float64      `json:"etaSeconds"`
	Segments           []SegmentDTO `json:"segments"`
	ActiveConnections  int          `json:"activeConnections"`
	MaxConnections     int          `json:"maxConnections"`
	ErrorCode          string       `json:"errorCode"`
	AddedAt            string       `json:"addedAt"`
	CompletedAt        string       `json:"completedAt"`
	Resumable          bool         `json:"resumable"`
	Protocol           string       `json:"protocol"`
	OpenFolderWhenDone bool         `json:"openFolderWhenDone"`
}

type ProbeDTO struct {
	URL         string `json:"url"`
	FinalURL    string `json:"finalUrl"`
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	Category    string `json:"category"`
	Size        int64  `json:"size"`
	Resumable   bool   `json:"resumable"`
	Directory   string `json:"directory"`
	ErrorCode   string `json:"errorCode"`
}

type AddDTO struct {
	URL                string `json:"url"`
	FileName           string `json:"fileName"`
	Directory          string `json:"directory"`
	Category           string `json:"category"`
	Connections        int    `json:"connections"`
	OpenFolderWhenDone bool   `json:"openFolderWhenDone"`
	StartNow           bool   `json:"startNow"`
}

type ClipboardPromptDTO struct {
	URL      string `json:"url"`
	FileName string `json:"fileName"`
	Host     string `json:"host"`
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func toDownloadDTO(s engine.Snapshot) DownloadDTO {
	eta := -1.0
	if s.ETAKnown {
		eta = s.ETA.Seconds()
	}
	segments := make([]SegmentDTO, len(s.Segments))
	for i, seg := range s.Segments {
		segments[i] = SegmentDTO{
			Start: seg.Start, Current: seg.Current, End: seg.End, State: string(seg.State),
			Speed: seg.Speed, RetryInSeconds: seg.RetryIn.Seconds(),
		}
	}
	return DownloadDTO{
		ID: string(s.ID), URL: s.URL, DisplayURL: s.DisplayURL, FileName: displayName(s),
		Directory: s.Directory, Category: string(s.Category), Status: string(s.Status), Size: s.Size,
		Downloaded: s.Downloaded, Speed: s.Speed, EtaSeconds: eta, Segments: segments,
		ActiveConnections: s.ActiveConnections, MaxConnections: s.MaxConnections,
		ErrorCode: string(s.ErrorCode), AddedAt: formatTime(s.AddedAt), CompletedAt: formatTime(s.CompletedAt),
		Resumable: s.Resumable, Protocol: s.Protocol, OpenFolderWhenDone: s.OpenFolderWhenDone,
	}
}

func displayName(s engine.Snapshot) string {
	if s.FileName != "" {
		return s.FileName
	}
	return fileNameHint(s.URL)
}

func fileNameHint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	base := path.Base(u.Path)
	if base == "/" || base == "." {
		return u.Host
	}
	if unescaped, err := url.PathUnescape(base); err == nil {
		return engine.SanitizeFileName(unescaped)
	}
	return engine.SanitizeFileName(base)
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host
}

func toDownloadDTOs(snaps []engine.Snapshot) []DownloadDTO {
	out := make([]DownloadDTO, len(snaps))
	for i, s := range snaps {
		out[i] = toDownloadDTO(s)
	}
	return out
}
