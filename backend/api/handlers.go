package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Sreenivas-Sadhu-Prabhakara/icslint/backend/domain"
)

// maxSourceBytes caps how much file text one request may carry, before the
// max-file-bytes setting is even consulted. It is the request-size rule, and it
// exists so that a client cannot make the server hold an arbitrary amount of
// text in memory while the setting is read out of the database.
const maxSourceBytes = 4 << 20

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	// The health endpoint counts the corpus rather than echoing a constant. A
	// server that is listening but has not seeded is not healthy for this app's
	// purposes, and a fixed "ok" would not say so.
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	rules, err := s.store.ListRules(r.Context(), pid, true)
	if err != nil {
		s.writeStoreError(w, r, "ListRules", err)
		return
	}
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok", Rules: len(rules)})
}

// --- the rule corpus --------------------------------------------------------

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	includeRetired := r.URL.Query().Get("includeRetired") == "true"

	rules, err := s.store.ListRules(r.Context(), pid, includeRetired)
	if err != nil {
		s.writeStoreError(w, r, "ListRules", err)
		return
	}
	writeJSON(w, http.StatusOK, rulesResponse{Rules: rulesToDTO(rules)})
}

func (s *Server) handleGetRule(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	rule, err := s.store.GetRule(r.Context(), pid, r.PathValue("code"))
	if err != nil {
		s.writeStoreError(w, r, "GetRule", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleResponse{Rule: ruleToDTO(rule)})
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req ruleUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	update, errs := req.toDomain()
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	if errs := update.Validate(); !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	rule, err := s.store.UpdateRule(r.Context(), pid, r.PathValue("code"), update)
	if err != nil {
		s.writeStoreError(w, r, "UpdateRule", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleResponse{Rule: ruleToDTO(rule)})
}

func (s *Server) handleSetRuleActive(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req ruleActiveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	if req.Active == nil {
		writeError(w, http.StatusBadRequest, "active", "this field is required")
		return
	}

	rule, err := s.store.SetRuleActive(r.Context(), pid, r.PathValue("code"), *req.Active)
	if err != nil {
		s.writeStoreError(w, r, "SetRuleActive", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleResponse{Rule: ruleToDTO(rule)})
}

// --- settings ---------------------------------------------------------------

func (s *Server) handleListSettings(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	settings, err := s.store.ListSettings(r.Context(), pid)
	if err != nil {
		s.writeStoreError(w, r, "ListSettings", err)
		return
	}
	writeJSON(w, http.StatusOK, settingsResponse{Settings: settingsToDTO(settings)})
}

func (s *Server) handleUpdateSetting(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req settingUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	if req.ValueInt == nil {
		writeError(w, http.StatusBadRequest, "valueInt", "this field is required")
		return
	}
	key := r.PathValue("key")
	if errs := domain.ValidateSettingValue(key, *req.ValueInt); !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	setting, err := s.store.UpdateSetting(r.Context(), pid, key, *req.ValueInt)
	if err != nil {
		s.writeStoreError(w, r, "UpdateSetting", err)
		return
	}
	writeJSON(w, http.StatusOK, settingResponse{Setting: settingToDTO(setting)})
}

// --- checking ---------------------------------------------------------------

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req checkRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	errs := domain.FieldErrors{}
	if req.Source == "" {
		errs.Add("source", "there is no file content to check")
	}
	if len(req.Source) > maxSourceBytes {
		errs.Add("source", "this request is larger than the "+strconv.Itoa(maxSourceBytes)+" bytes one request may carry")
	}
	if n := len(req.Filename); n > domain.MaxFilenameChars {
		errs.Add("filename", "the file name must be 200 characters or fewer")
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	report, err := s.check(r, pid, req.Filename, req.Source)
	if err != nil {
		s.writeStoreError(w, r, "check", err)
		return
	}
	writeJSON(w, http.StatusOK, reportResponse{Report: reportToDTO(report)})
}

// check reads the corpus and the settings and runs the evaluator. It is the one
// place a report is produced, so the interface, the command line and the saved
// reports cannot disagree about what this app says about a file.
func (s *Server) check(r *http.Request, pid int64, filename, source string) (domain.Report, error) {
	rules, err := s.store.ListRules(r.Context(), pid, true)
	if err != nil {
		return domain.Report{}, err
	}
	settings, err := s.store.ListSettings(r.Context(), pid)
	if err != nil {
		return domain.Report{}, err
	}
	name := strings.TrimSpace(filename)
	if name == "" {
		name = "(pasted text)"
	}
	return domain.Evaluate(source, name, domain.NewRuleSet(rules), domain.LintSettingsFrom(settings)), nil
}

// --- saved reports ----------------------------------------------------------

func (s *Server) handleListScans(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "limit", "limit must be a positive whole number")
			return
		}
		limit = parsed
	}

	scans, err := s.store.ListScans(r.Context(), pid, limit)
	if err != nil {
		s.writeStoreError(w, r, "ListScans", err)
		return
	}
	writeJSON(w, http.StatusOK, scansResponse{Scans: scansToDTO(scans)})
}

func (s *Server) handleGetScan(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	id, parseErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if parseErr != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id", "the report id must be a positive whole number")
		return
	}

	scan, err := s.store.GetScan(r.Context(), pid, id)
	if err != nil {
		s.writeStoreError(w, r, "GetScan", err)
		return
	}
	writeJSON(w, http.StatusOK, scanToDTO(scan))
}

func (s *Server) handleCreateScan(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req saveScanRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}

	errs := domain.FieldErrors{}
	scanDate, dateErr := domain.ParseDate(req.ScanDate)
	if dateErr != nil {
		errs.Add("scanDate", dateErr.Error())
	}
	if len(req.Source) > maxSourceBytes {
		errs.Add("source", "this request is larger than the "+strconv.Itoa(maxSourceBytes)+" bytes one request may carry")
	}

	in := domain.ScanInput{
		Reference: strings.TrimSpace(req.Reference),
		Title:     strings.TrimSpace(req.Title),
		Filename:  strings.TrimSpace(req.Filename),
		ScanDate:  scanDate,
		Source:    req.Source,
	}
	for field, msg := range in.Validate() {
		// A missing date is already reported above, in the parser's own words;
		// do not also report it as "required".
		if field == "scanDate" && dateErr != nil {
			continue
		}
		errs.Add(field, msg)
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	report, err := s.check(r, pid, in.Filename, in.Source)
	if err != nil {
		s.writeStoreError(w, r, "check", err)
		return
	}
	if report.TooLarge {
		writeError(w, http.StatusBadRequest, "source",
			"this file is larger than the limit in the settings, so it was not read and there is no report to save")
		return
	}
	if report.Truncated {
		writeError(w, http.StatusBadRequest, "source",
			"this file produced more findings than the limit in the settings, so the list is not the whole one and saving it would be saving a part as if it were all")
		return
	}

	scan, err := s.store.CreateScan(r.Context(), pid, in, report)
	if err != nil {
		s.writeStoreError(w, r, "CreateScan", err)
		return
	}
	writeJSON(w, http.StatusCreated, scanToDTO(scan))
}
