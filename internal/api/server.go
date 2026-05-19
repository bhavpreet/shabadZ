package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bhav-agarwal/zhabadz/internal/audio"
	"github.com/bhav-agarwal/zhabadz/internal/db"
	"github.com/bhav-agarwal/zhabadz/internal/fingerprint"
)

type Server struct {
	db      *db.DB
	mux     *http.ServeMux
	dataDir string
	port    int
}

type RecognitionResult struct {
	Shabad     db.Shabad `json:"shabad"`
	Score      int       `json:"score"`
	Confidence float64   `json:"confidence"`
}

type RecognitionResponse struct {
	Results []RecognitionResult `json:"results"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func NewServer(database *db.DB, dataDir string, port int) *Server {
	s := &Server{
		db:      database,
		mux:     http.NewServeMux(),
		dataDir: dataDir,
		port:    port,
	}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/api/recognize", s.handleRecognize)
	s.mux.HandleFunc("/api/shabads", s.handleShabads)
	s.mux.HandleFunc("/api/shabads/", s.handleShabadByID)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Start() error {
	addr := fmt.Sprintf(":%d", s.port)
	log.Printf("API server listening on %s", addr)
	return http.ListenAndServe(addr, s)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: msg})
}

func (s *Server) handleRecognize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	r.ParseMultipartForm(32 << 20)
	file, _, err := r.FormFile("audio")
	if err != nil {
		writeError(w, http.StatusBadRequest, "audio file required: "+err.Error())
		return
	}
	defer file.Close()

	tmpPath := filepath.Join(os.TempDir(), "zhabadz_recv.wav")
	out, err := os.Create(tmpPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create temp file: "+err.Error())
		return
	}
	io.Copy(out, file)
	out.Close()
	defer os.Remove(tmpPath)

	decoder, err := audio.ReadWAV(tmpPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "decode audio: "+err.Error())
		return
	}

	decoder.Resample(fingerprint.SampleRate())
	decoder.ApplyHighpass(fingerprint.HighpassCutoff())

	results, err := s.recognize(decoder)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "recognition failed: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, results)
}

func (s *Server) recognize(decoder *audio.Decoder) (*RecognitionResponse, error) {
	spectrogram := fingerprint.ComputeFFT(decoder.Samples())
	mags := fingerprint.Magnitudes(spectrogram)
	peaks := fingerprint.ExtractPeaks(mags)
	queryHashes := fingerprint.ComputeHashes(peaks, 0)

	uniqueHashes := make(map[uint32]bool)
	for _, h := range queryHashes {
		uniqueHashes[h.Hash] = true
	}

	hashList := make([]uint32, 0, len(uniqueHashes))
	for h := range uniqueHashes {
		hashList = append(hashList, h)
	}

	dbResults, err := s.db.GetFingerprintsByHash(hashList)
	if err != nil {
		return nil, fmt.Errorf("query fingerprints: %w", err)
	}

	songHashes := make(map[int64][]fingerprint.Hash)
	for _, fh := range dbResults {
		songHashes[fh.ShabadID] = append(songHashes[fh.ShabadID], fingerprint.Hash{
			Hash: fh.HashValue,
			Time: fh.Offset,
		})
	}

	songHashMap := make(map[uint32][]fingerprint.Hash)
	for _, fh := range dbResults {
		songHashMap[fh.HashValue] = append(songHashMap[fh.HashValue], fingerprint.Hash{
			Hash: fh.HashValue,
			Time: fh.Offset,
		})
	}

	matches := fingerprint.MatchHashes(queryHashes, songHashes, songHashMap)

	var results []RecognitionResult
	for _, m := range matches {
		shabad, err := s.db.GetShabad(m.SongID)
		if err != nil {
			continue
		}
		results = append(results, RecognitionResult{
			Shabad:     *shabad,
			Score:      m.Score,
			Confidence: m.Confidence,
		})
	}

	if results == nil {
		results = []RecognitionResult{}
	}

	return &RecognitionResponse{Results: results}, nil
}

func (s *Server) handleShabads(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listShabads(w, r)
	case http.MethodPost:
		s.addShabad(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) listShabads(w http.ResponseWriter, r *http.Request) {
	shabads, err := s.db.ListShabads()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if shabads == nil {
		shabads = []db.Shabad{}
	}
	writeJSON(w, http.StatusOK, shabads)
}

func (s *Server) addShabad(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(64 << 20)

	title := r.FormValue("title")
	raag := r.FormValue("raag")
	writer := r.FormValue("writer")

	if title == "" {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}

	file, _, err := r.FormFile("audio")
	if err != nil {
		writeError(w, http.StatusBadRequest, "audio file required: "+err.Error())
		return
	}
	defer file.Close()

	filename := sanitizeFilename(title) + ".wav"
	audioPath := filepath.Join(s.dataDir, filename)

	out, err := os.Create(audioPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "save audio: "+err.Error())
		return
	}
	io.Copy(out, file)
	out.Close()

	decoder, err := audio.ReadWAV(audioPath)
	if err != nil {
		os.Remove(audioPath)
		writeError(w, http.StatusBadRequest, "decode audio: "+err.Error())
		return
	}

	duration := decoder.Duration()
	decoder.Resample(fingerprint.SampleRate())
	decoder.ApplyHighpass(fingerprint.HighpassCutoff())

	shabadID, err := s.db.AddShabad(title, raag, writer, duration, filename)
	if err != nil {
		os.Remove(audioPath)
		writeError(w, http.StatusInternalServerError, "save shabad: "+err.Error())
		return
	}

	spectrogram := fingerprint.ComputeFFT(decoder.Samples())
	mags := fingerprint.Magnitudes(spectrogram)
	peaks := fingerprint.ExtractPeaks(mags)
	hashes := fingerprint.ComputeHashes(peaks, shabadID)

	dbEntries := make([]db.HashEntry, len(hashes))
	for i, h := range hashes {
		dbEntries[i] = db.HashEntry{Hash: h.Hash, Offset: h.Time}
	}

	if err := s.db.InsertFingerprints(shabadID, dbEntries); err != nil {
		os.Remove(audioPath)
		s.db.DeleteShabad(shabadID)
		writeError(w, http.StatusInternalServerError, "save fingerprints: "+err.Error())
		return
	}

	shabad, err := s.db.GetShabad(shabadID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "retrieve shabad: "+err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, shabad)
}

func (s *Server) handleShabadByID(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/shabads/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusBadRequest, "shabad ID required")
		return
	}

	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid shabad ID")
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.getShabad(w, id)
	case http.MethodDelete:
		s.deleteShabad(w, id)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) getShabad(w http.ResponseWriter, id int64) {
	shabad, err := s.db.GetShabad(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, shabad)
}

func (s *Server) deleteShabad(w http.ResponseWriter, id int64) {
	if err := s.db.DeleteShabad(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func sanitizeFilename(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" {
		name = "unknown"
	}
	return name
}
