package db

import "time"

const (
	MaxConnAttempts = 10
	ConnRetryDelay  = 3 * time.Second
)
