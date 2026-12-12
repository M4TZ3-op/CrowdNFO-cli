package api

import (
	"fmt"
	"strings"
)

type ErrorKind string

const (
	KindAuth        ErrorKind = "auth"
	KindValidation  ErrorKind = "validation"
	KindNotFound    ErrorKind = "not-found"
	KindRateLimited ErrorKind = "rate-limited"
	KindServer      ErrorKind = "server"
	KindNetwork     ErrorKind = "network"
	KindUnexpected  ErrorKind = "unexpected"
)

// APIError describes a failed API call. Messages never contain the API key.
type APIError struct {
	Kind       ErrorKind
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	if e.StatusCode > 0 {
		return fmt.Sprintf("%s (HTTP %d)", e.Message, e.StatusCode)
	}
	return e.Message
}

type submissionResponse struct {
	IsNewFile     *bool  `json:"isNewFile"`
	IsNewFileList *bool  `json:"isNewFileList"`
	Status        string `json:"status"`
	Message       string `json:"message"`
	Title         string `json:"title"`
	Detail        string `json:"detail"`
	ReleaseID     int    `json:"releaseId"`
	FileID        string `json:"fileId"`
	FileListID    string `json:"fileListId"`
}

func (r submissionResponse) serverMessage() string {
	for _, candidate := range []string{r.Message, r.Detail, r.Title} {
		if strings.TrimSpace(candidate) != "" {
			return candidate
		}
	}
	return ""
}

func (r submissionResponse) describe() string {
	var parts []string
	if r.Status != "" {
		parts = append(parts, "status="+r.Status)
	}
	if r.FileID != "" {
		parts = append(parts, "fileId="+r.FileID)
	}
	if r.FileListID != "" {
		parts = append(parts, "fileListId="+r.FileListID)
	}
	if r.ReleaseID != 0 {
		parts = append(parts, fmt.Sprintf("releaseId=%d", r.ReleaseID))
	}
	if message := r.serverMessage(); message != "" {
		parts = append(parts, message)
	}
	return strings.Join(parts, ", ")
}
