package main

// DatabaseStatus represents the status of a Neo4j database
type DatabaseStatus struct {
	Name          string
	Address       string
	CurrentStatus string // "online", "offline", "unknown"
}

// IsOnline returns true if the database is online
func (d DatabaseStatus) IsOnline() bool {
	return d.CurrentStatus == "online"
}

// Transaction represents an active Neo4j transaction
type Transaction struct {
	Database        string
	TransactionID   string
	CurrentQueryID  string
	Status          string
	ActiveLockCount int64
	PageHits        int64
	ElapsedTimeMs   int64
	CPUTimeMs       int64
	WaitTimeMs      int64
	IdleTimeMs      int64
}

// TransactionCount represents the count of transactions per database
type TransactionCount struct {
	Database string
	Count    int64
}
