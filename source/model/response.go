package model

type MetadataResponse struct {
	Status        bool   `json:"status"`
	Message       string `json:"message"`
	TimeExecution string `json:"time_execution"`
}

type Response struct {
	Metadata MetadataResponse `json:"metadata"`
	Data     any              `json:"data"`
}
