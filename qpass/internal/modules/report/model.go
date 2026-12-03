package report

type TicketCounts struct {
	Total     int `json:"total"`
	Waiting   int `json:"waiting"`
	Called    int `json:"called"`
	Serving   int `json:"serving"`
	Completed int `json:"completed"`
	Skipped   int `json:"skipped"`
	Cancelled int `json:"cancelled"`
}

type CounterCounts struct {
	Total  int `json:"total"`
	Active int `json:"active"`
	Open   int `json:"open"`
	Paused int `json:"paused"`
	Closed int `json:"closed"`
}

type DashboardServiceItem struct {
	ServiceID      string `json:"service_id"`
	Name           string `json:"name"`
	Prefix         string `json:"prefix"`
	WaitingCount   int    `json:"waiting_count"`
	ServingCount   int    `json:"serving_count"`
	CompletedCount int    `json:"completed_count"`
}

type Dashboard struct {
	BranchID               string                 `json:"branch_id"`
	BusinessDate           string                 `json:"business_date"`
	Timezone               string                 `json:"timezone"`
	Tickets                TicketCounts           `json:"tickets"`
	UnresolvedPreviousDays int                    `json:"unresolved_previous_days"`
	Counters               CounterCounts          `json:"counters"`
	Services               []DashboardServiceItem `json:"services"`
}

type ServiceReport struct {
	ServiceID         string  `json:"service_id"`
	ServiceName       string  `json:"service_name"`
	Prefix            string  `json:"prefix"`
	TotalTickets      int     `json:"total_tickets"`
	CompletedTickets  int     `json:"completed_tickets"`
	SkippedTickets    int     `json:"skipped_tickets"`
	CancelledTickets  int     `json:"cancelled_tickets"`
	AvgWaitSeconds    float64 `json:"avg_wait_seconds"`
	AvgServiceSeconds float64 `json:"avg_service_seconds"`
}

type CounterReport struct {
	CounterID         string  `json:"counter_id"`
	CounterCode       string  `json:"counter_code"`
	CounterName       string  `json:"counter_name"`
	CalledCount       int     `json:"called_count"`
	CompletedCount    int     `json:"completed_count"`
	SkippedCount      int     `json:"skipped_count"`
	AvgServiceSeconds float64 `json:"avg_service_seconds"`
}

type PeakHour struct {
	Hour        int `json:"hour"`
	TicketCount int `json:"ticket_count"`
}

type SummaryReport struct {
	BranchID          string          `json:"branch_id"`
	Timezone          string          `json:"timezone"`
	FromDate          string          `json:"from_date"`
	ToDate            string          `json:"to_date"`
	Tickets           TicketCounts    `json:"tickets"`
	AvgWaitSeconds    float64         `json:"avg_wait_seconds"`
	AvgServiceSeconds float64         `json:"avg_service_seconds"`
	Services          []ServiceReport `json:"services"`
	Counters          []CounterReport `json:"counters"`
	PeakHours         []PeakHour      `json:"peak_hours"`
}
