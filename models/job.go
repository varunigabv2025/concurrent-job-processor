package models

import "time"

type Status string

const (
	Pending    Status = "Pending"
	Processing Status = "Processing"
	Completed  Status = "Completed"
	Failed     Status = "Failed"
)

type Request struct {
	Type      string `json:"type"`
	Payload   string `json:"payload"`
	FailFirst int    `json:"fail_first"`
}

type Job struct {
	Request
	ID          string     `json:"id"`
	Status      Status     `json:"status"`
	Attempts    int        `json:"attempts"`
	Retries     int        `json:"retries"`
	Result      string     `json:"result"`
	Error       string     `json:"error"`
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at"`
}
