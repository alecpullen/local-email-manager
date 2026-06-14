package models

import "time"

type Email struct {
	ID           string
	Account      string
	ThreadID     string
	Sender       string
	SenderDomain string
	Subject      string
	Body         string
	ReceivedAt   time.Time
	Headers      map[string]string
}

type Classification struct {
	Action       string `json:"action"`
	Account      string `json:"account"`
	Reason       string `json:"reason"`
	Summary      string `json:"summary"`
	Sender       string `json:"sender"`
	Subject      string `json:"subject"`
	Code         string `json:"code"`
	CodeSource   string `json:"code_source"`
	SecurityType string `json:"security_type"`
	SubType      string `json:"sub_type"`
	Urgency      string `json:"urgency"`
	LinkHint     string `json:"link_hint"`
	Amount       string `json:"amount"`
	DueDate      string `json:"due_date"`
}

type Account struct {
	Name      string
	Email     string
	TokenPath string
}
