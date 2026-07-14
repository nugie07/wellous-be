package main

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AssignJob struct {
	mu        sync.Mutex
	ID        string
	Total     int
	Done      int
	Failed    int
	Status    string // "processing" | "completed"
	CreatedAt time.Time
}

var globalAssignJobs sync.Map

func newAssignJob(total int) *AssignJob {
	job := &AssignJob{
		ID:        uuid.NewString(),
		Total:     total,
		Done:      0,
		Failed:    0,
		Status:    "processing",
		CreatedAt: time.Now(),
	}
	globalAssignJobs.Store(job.ID, job)
	return job
}

func (j *AssignJob) increment(failed bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Done++
	if failed {
		j.Failed++
	}
}

func (j *AssignJob) complete() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Status = "completed"
}

func jobToResponse(j *AssignJob) gin.H {
	j.mu.Lock()
	defer j.mu.Unlock()
	return gin.H{
		"job_id": j.ID,
		"total":  j.Total,
		"done":   j.Done,
		"failed": j.Failed,
		"status": j.Status,
	}
}
