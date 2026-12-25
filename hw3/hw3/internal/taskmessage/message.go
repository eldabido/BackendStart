package taskmessage

import "encoding/json"

const QueueName = "image_tasks"

type Filter struct {
	Name string `json:"name"`
	Parameters json.RawMessage `json:"parameters,omitempty"`
}

type TaskInput struct {
	Filter Filter `json:"filter"`
	Image string `json:"image"`
}

type TaskMessage struct {
	TaskID string `json:"task_id"`
	Input TaskInput `json:"input"`
}

type CommitRequest struct {
	TaskID string `json:"task_id"`
	Result string `json:"result,omitempty"`
	Error string `json:"error,omitempty"`
}