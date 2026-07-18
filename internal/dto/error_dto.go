package dto

// ErrorResponse is the JSON body returned for every non-2xx API response.
type ErrorResponse struct {
	Error string `json:"error"`
}
