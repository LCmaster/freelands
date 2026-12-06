package network

import (
	"encoding/json"
	"net/http"
)

type ProtocolVersionResponse struct {
	Version           string   `json:"version"`
	SupportedVersions []string `json:"supported_versions"`
}

type EndpointInfoResponse struct {
	Http      string `json:"http"`
	Websocket string `json:"websocket"`
}

type InfoResponse struct {
	Name      string                  `json:"name"`
	Version   string                  `json:"version"`
	Protocol  ProtocolVersionResponse `json:"protocol"`
	Endpoints EndpointInfoResponse    `json:"endpoints"`
}

type infoHandler struct {
	Name                      string
	Version                   string
	ProtocolVersion           string
	SupportedProtocolVersions []string
	HttpEndpoint              string
	WebsocketEndpoint         string
}

func (h *infoHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	res := InfoResponse{
		Name:    h.Name,
		Version: h.Version,
		Protocol: ProtocolVersionResponse{
			Version:           h.ProtocolVersion,
			SupportedVersions: h.SupportedProtocolVersions,
		},
		Endpoints: EndpointInfoResponse{
			Http:      h.HttpEndpoint,
			Websocket: h.WebsocketEndpoint,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
