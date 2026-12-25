package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"task-service1/internal/taskmessage"
)

// completeResult отправляет готовый результат задачи из процессора в API.
func completeResult(client *http.Client, completeURL, completeToken string, result taskmessage.CompleteRequest) (int, error) {
	// Кодируем ID задачи и результат в JSON для тела запроса.
	body, err := json.Marshal(result)
	if err != nil {
		return 0, err
	}
	// bytes.NewReader позволяет HTTP-клиенту читать JSON из среза байтов.
	req, err := http.NewRequest(http.MethodPost, completeURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-type", "application/json")
	// API проверяет общий токен перед сохранением результата.
	req.Header.Set("Complete-Token", completeToken)
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	// По коду ответа решаем, что делать с сообщением в очереди.
	return resp.StatusCode, nil
}