package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type gbFile struct {
	ID        json.Number `json:"_idRow"`
	Downloads *int        `json:"_nDownloadCount"`
	Name      string      `json:"_sFile"`
	URL       string      `json:"_sDownloadUrl"`
	Version   string      `json:"_sVersion"`
	Size      int64       `json:"_nFilesize"`
}
type gbMod struct {
	ID             int    `json:"_idRow"`
	Name           string `json:"_sName"`
	Text           string `json:"_sText"`
	Description    string `json:"_sDescription"`
	Summary        string `json:"_sDescriptionShort"`
	Likes          int    `json:"_nLikeCount"`
	Downloads      *int   `json:"_nDownloadCount"`
	DownloadsTotal *int   `json:"_nTotalDownloadCount"`
	Media          struct {
		Images []gbImage `json:"_aImages"`
	} `json:"_aPreviewMedia"`
	Version string `json:"_sVersion"`
	Updates []struct {
		Version       string `json:"_sVersion"`
		UpdateVersion string `json:"_sUpdateVersion"`
	} `json:"_aLatestUpdates"`
	Views     int `json:"_nViewCount"`
	Submitter struct {
		Name string `json:"_sName"`
	} `json:"_aSubmitter"`
	Files []gbFile `json:"_aFiles"`
}

var gbClient = &http.Client{Transport: gbHTTPTransport(), Timeout: 90 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 8 || req.URL.Scheme != "https" {
		return fmt.Errorf("Unsafe redirect")
	}
	return nil
}}

func gbGet(endpoint string, v any) error {
	resp, e := gbRequest(gbClient, endpoint, gbMetadataTimeout)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return gbHTTPStatusError(resp.StatusCode)
	}
	e = json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(v)
	if e != nil {
		gbNetworkLog(fmt.Sprintf("GameBanana response decode failed: %T: %v", e, e))
	}
	return e
}
func gbFetch(sort string, page int, query string) ([]gbMod, error) {
	q := url.Values{"_nPage": {fmt.Sprint(page)}, "_nPerpage": {"20"}, "_aFilters[Generic_Game]": {"26242"}, "_sSort": {"Generic_" + sort}}
	if query != "" {
		q.Set("_aFilters[Generic_Name]", query)
	}
	var data struct {
		Records []gbMod `json:"_aRecords"`
	}
	e := gbGet("https://gamebanana.com/apiv11/Mod/Index?"+q.Encode(), &data)
	for i := range data.Records {
		if data.Records[i].Downloads == nil {
			data.Records[i].Downloads = data.Records[i].DownloadsTotal
		}
	}
	return data.Records, e
}

// Feed rows may omit counts. A complete file list with counts is a fallback,
// never treat a missing count as zero or as an unavailable download.
func (m gbMod) downloadCount() *int {
	if m.Downloads != nil && *m.Downloads >= 0 {
		return m.Downloads
	}
	if m.DownloadsTotal != nil && *m.DownloadsTotal >= 0 {
		return m.DownloadsTotal
	}
	if len(m.Files) == 0 {
		return nil
	}
	total := 0
	seen := map[string]bool{}
	for _, f := range m.Files {
		if f.Downloads == nil || *f.Downloads < 0 {
			return nil
		}
		k := gbFileIdentity(f)
		if seen[k] {
			continue
		}
		seen[k] = true
		if *f.Downloads > int(^uint(0)>>1)-total {
			return nil
		}
		total += *f.Downloads
	}
	return &total
}
func (m gbMod) downloadLabel() string {
	if n := m.downloadCount(); n != nil {
		return fmt.Sprintf("%d downloads", *n)
	}
	return "Downloads unavailable"
}
func (m gbMod) statsLabel() string {
	if n := m.downloadCount(); n != nil {
		return fmt.Sprintf("%d likes  •  %d downloads  •  %d views", m.Likes, *n, m.Views)
	}
	return fmt.Sprintf("%d likes  •  %d views", m.Likes, m.Views)
}

func mergeGBStats(m *gbMod, extra gbMod) {
	if m.Downloads == nil {
		m.Downloads = extra.Downloads
	}
	if m.DownloadsTotal == nil {
		m.DownloadsTotal = extra.DownloadsTotal
	}
	if m.Files == nil {
		m.Files = extra.Files
	} else {
		for i := range m.Files {
			for _, f := range extra.Files {
				if gbFileIdentity(m.Files[i]) == gbFileIdentity(f) {
					if m.Files[i].Downloads == nil {
						m.Files[i].Downloads = f.Downloads
					}
					if m.Files[i].URL == "" {
						m.Files[i].URL = f.URL
					}
					if m.Files[i].Name == "" {
						m.Files[i].Name = f.Name
					}
					if m.Files[i].ID == "" {
						m.Files[i].ID = f.ID
					}
					if m.Files[i].Version == "" {
						m.Files[i].Version = f.Version
					}
					if m.Files[i].Size == 0 {
						m.Files[i].Size = f.Size
					}
					break
				}
			}
		}
	}
	if m.Version == "" {
		m.Version = extra.Version
	}
}

// Only metadata is fetched; no archive downloads are triggered while browsing.
func gbAvailabilityDetail(id int) (gbMod, error) {
	var m gbMod
	q := url.Values{"_csvProperties": {"_idRow,_sName,_aFiles,_sVersion,_nDownloadCount"}}
	e := gbGet(fmt.Sprintf("https://gamebanana.com/apiv11/Mod/%d?", id)+q.Encode(), &m)
	if gbTransportFailure(e) {
		return m, e
	}
	if e != nil || m.Files == nil || m.downloadCount() == nil {
		var extra gbMod
		if pe := gbGet(fmt.Sprintf("https://gamebanana.com/apiv11/Mod/%d/ProfilePage", id), &extra); pe == nil {
			mergeGBStats(&m, extra)
			e = nil
		}
	}
	if e == nil {
		m.ID = id
		if m.Version == "" && len(m.Files) == 1 {
			m.Version = m.Files[0].Version
		}
	}
	return m, e
}

func gbDetail(id int) (gbMod, error) {
	var m gbMod
	e := gbGet(fmt.Sprintf("https://gamebanana.com/apiv11/Mod/%d/ProfilePage", id), &m)
	if e != nil {
		return m, e
	}
	// Some profile responses omit fields. Fetch the explicit properties as a fallback.
	if m.descriptionText() == "" || len(m.Media.Images) <= 1 || len(m.Files) == 0 || m.Version == "" || m.downloadCount() == nil {
		var extra gbMod
		q := url.Values{"_csvProperties": {"_idRow,_sName,_sText,_aPreviewMedia,_aFiles,_sVersion,_aSubmitter,_nDownloadCount"}}
		if gbGet(fmt.Sprintf("https://gamebanana.com/apiv11/Mod/%d?", id)+q.Encode(), &extra) == nil {
			if m.descriptionText() == "" {
				m.Text = extra.Text
				m.Description = extra.Description
			}
			if len(extra.Media.Images) > len(m.Media.Images) {
				m.Media = extra.Media
			}
			mergeGBStats(&m, extra)
			if m.Version == "" {
				m.Version = extra.Version
			}
		}
	}
	if m.Version == "" && len(m.Updates) > 0 {
		m.Version = m.Updates[0].Version
		if m.Version == "" {
			m.Version = m.Updates[0].UpdateVersion
		}
	}
	if m.Version == "" && len(m.Files) == 1 {
		m.Version = m.Files[0].Version
	}
	return m, nil
}

var gbHidden = regexp.MustCompile(`(?is)<(?:script|style)\b[^>]*>.*?</(?:script|style)\s*>`)
var gbBreak = regexp.MustCompile(`(?i)<(?:br\b[^>]*|/(?:p|div|li|h[1-6]|ul|ol|blockquote|tr)\s*)>`)
var gbList = regexp.MustCompile(`(?i)<li\b[^>]*>`)
var gbTag = regexp.MustCompile(`(?s)<[^>]*>`)
var gbSpaces = regexp.MustCompile(`[ \t\r\x{00a0}]+`)
var gbBlank = regexp.MustCompile(`\n{3,}`)

func plainGB(s string) string {
	s = gbHidden.ReplaceAllString(s, "")
	s = gbBreak.ReplaceAllString(s, "\n")
	s = gbList.ReplaceAllString(s, "• ")
	s = html.UnescapeString(gbTag.ReplaceAllString(s, ""))
	s = gbSpaces.ReplaceAllString(s, " ")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(gbBlank.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}
func (m gbMod) descriptionText() string {
	for _, s := range []string{m.Text, m.Description, m.Summary} {
		if t := plainGB(s); t != "" {
			return t
		}
	}
	return ""
}
func gbSupported(f gbFile) bool {
	return safeZipPart(f.Name) && validGBDownloadURL(f.URL) && supportedArchive(f.Name)
}

type gbProgress struct {
	Name, Phase string
	Done, Total int64
	Rate        float64
}

func (p gbProgress) percent() int {
	if p.Total <= 0 {
		return 0
	}
	n := p.Done * 100 / p.Total
	if n > 100 {
		n = 100
	}
	if n < 0 {
		n = 0
	}
	return int(n)
}
func gbSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	if n >= 1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%d B", n)
}
func copyGB(out io.Writer, in io.Reader, total int64, progress func(gbProgress)) (int64, error) {
	return copyGBLimited(out, in, total, progress, 4<<30)
}
func copyGBLimited(out io.Writer, in io.Reader, total int64, progress func(gbProgress), limit int64) (int64, error) {
	var done int64
	start, last := time.Now(), time.Time{}
	buf := make([]byte, 128*1024)
	if progress != nil {
		progress(gbProgress{Total: total})
	}
	for {
		n, err := in.Read(buf)
		if n > 0 {
			if done+int64(n) > limit {
				return done, errCheckBudget
			}
			written, werr := out.Write(buf[:n])
			done += int64(written)
			if werr != nil {
				return done, werr
			}
			if written != n {
				return done, io.ErrShortWrite
			}
			now := time.Now()
			if progress != nil && now.Sub(last) >= 150*time.Millisecond {
				progress(gbProgress{Done: done, Total: total, Rate: float64(done) / now.Sub(start).Seconds()})
				last = now
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return done, err
		}
	}
	if total >= 0 && done != total {
		return done, fmt.Errorf("Incomplete download: expected %d bytes, got %d", total, done)
	}
	if progress != nil {
		progress(gbProgress{Done: done, Total: total, Rate: float64(done) / time.Since(start).Seconds()})
	}
	return done, nil
}

func gbDownload(f gbFile, dir string, progress func(gbProgress)) (string, error) {
	return gbDownloadLimited(f, dir, progress, 4<<30)
}
func gbDownloadLimited(f gbFile, dir string, progress func(gbProgress), limit int64) (string, error) {
	if !validGBDownloadURL(f.URL) {
		return "", fmt.Errorf("Unrecognized download host")
	}
	if !safeZipPart(f.Name) || !validPart(f.Name) || !safeArchiveBase(f.Name) {
		return "", fmt.Errorf("Unsafe file name")
	}
	if !supportedArchive(f.Name) {
		return "", fmt.Errorf("Only ZIP, RAR, 7z and LSMOD downloads are supported")
	}
	client := *gbClient
	client.CheckRedirect = gbDownloadRedirect
	r, e := gbRequest(&client, f.URL, 0)
	if e != nil {
		return "", e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		if r.StatusCode == 404 || r.StatusCode == 410 {
			return "", fmt.Errorf("%w: download HTTP %d", errPackageUnavailable, r.StatusCode)
		}
		return "", fmt.Errorf("Download HTTP %d", r.StatusCode)
	}
	if r.ContentLength > limit {
		return "", errCheckBudget
	}
	p := filepath.Join(dir, f.Name)
	out, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.Remove(p)
		}
	}()
	n, e := copyGBLimited(out, r.Body, r.ContentLength, progress, limit)
	ce := out.Close()
	if e != nil {
		return "", e
	}
	if ce != nil {
		return "", ce
	}
	if n > 4<<30 {
		return "", fmt.Errorf("Download exceeds limit")
	}
	complete = true
	return p, nil
}

func gbDownloadRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 8 || !validGBDownloadURL(req.URL.String()) {
		return fmt.Errorf("Unsafe download redirect")
	}
	return nil
}
