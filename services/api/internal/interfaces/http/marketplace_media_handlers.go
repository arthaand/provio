package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"PROVIO/api/internal/application/channelintegration"
)

// marketplaceMediaHandlers forwards product images and videos to a connected
// marketplace store and answers the hosted URL. PROViO stores no file. Its own
// type so shopeeHandlers does not grow.
type marketplaceMediaHandlers struct{ ci *shopeeHandlers }

// maxMediaRequestBytes fits the largest file (30 MB video) as base64 in JSON.
const maxMediaRequestBytes = channelintegration.MaxMediaUploadBytes*4/3 + (1 << 20)

// upload takes JSON {channel_account_id, kind: IMAGE|VIDEO, variant, filename,
// data_base64}. The file travels as base64 so the request stays
// application/json, the API's CSRF guard for state-changing requests.
func (h *marketplaceMediaHandlers) upload(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		ChannelAccountID string `json:"channel_account_id"`
		Kind             string `json:"kind"`
		Variant          bool   `json:"variant"`
		Filename         string `json:"filename"`
		DataBase64       string `json:"data_base64"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMediaRequestBytes)).Decode(&req); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "media_too_large", "file terlalu besar atau body tidak valid")
		return
	}
	raw := req.DataBase64
	if i := strings.Index(raw, ","); i >= 0 && strings.HasPrefix(raw, "data:") {
		raw = raw[i+1:] // a data URL
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(data) == 0 {
		writeError(w, http.StatusBadRequest, "file_required", "file gambar atau video kosong atau rusak")
		return
	}
	kind := channelintegration.MediaImage
	if strings.EqualFold(req.Kind, string(channelintegration.MediaVideo)) {
		kind = channelintegration.MediaVideo
	}
	res, err := h.ci.svc.UploadMarketplaceMedia(r.Context(), p.MerchantID, channelintegration.MarketplaceMediaInput{
		ChannelAccountID: req.ChannelAccountID,
		Kind:             kind,
		Variant:          req.Variant,
		Filename:         req.Filename,
		Data:             data,
	})
	switch {
	case errors.Is(err, channelintegration.ErrIntegrationDisabled):
		writeError(w, http.StatusConflict, "marketplace_integration_disabled", err.Error())
	case errors.Is(err, channelintegration.ErrMediaRejected), errors.Is(err, channelintegration.ErrMediaUnsupported):
		writeError(w, http.StatusUnprocessableEntity, "media_rejected", err.Error())
	case errors.Is(err, channelintegration.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case err != nil:
		h.ci.writeIntegrationError(w, err)
	default:
		writeJSON(w, http.StatusOK, res)
	}
}
