package main

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

type resolvedPlayerReference struct {
	PlayerRef ShortlistPlayerRef `json:"playerRef"`
	State     string             `json:"state"`
	Player    *referencedPlayer  `json:"player,omitempty"`
	// CurrencySymbol is what the player's value and wage are in.
	CurrencySymbol string `json:"currencySymbol,omitempty"`
}
type referencedPlayer struct {
	UID                 int64    `json:"uid"`
	Name                string   `json:"name"`
	Age                 string   `json:"age"`
	Club                string   `json:"club"`
	Position            string   `json:"position"`
	ParsedPositions     []string `json:"parsedPositions"`
	Overall             int      `json:"overall"`
	TransferValue       string   `json:"transfer_value"`
	TransferValueAmount int64    `json:"transferValueAmount"`
	Wage                string   `json:"wage"`
	WageAmount          int64    `json:"wageAmount"`
}

func newReferencedPlayer(p *Player) *referencedPlayer {
	return &referencedPlayer{
		UID: p.UID, Name: p.Name, Age: p.Age(), Club: p.Club(),
		Position: p.Position(), ParsedPositions: p.ParsedPositions(), Overall: p.Overall(),
		TransferValue: p.TransferValue(), TransferValueAmount: p.TransferValueAmount,
		Wage: p.Wage(), WageAmount: p.WageAmount,
	}
}

// Resolve live data without copying it into durable profile documents.
func playerReferencesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var request struct {
		References []ShortlistPlayerRef `json:"references"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&request); err != nil || len(request.References) > 2000 {
		WriteErrorResponse(w, r, "invalid_references", "Invalid Player references", nil, http.StatusBadRequest)
		return
	}
	groups := map[string]map[int64]*referencedPlayer{}
	states := map[string]string{}
	currencies := map[string]string{}
	for _, ref := range request.References {
		if _, err := uuid.Parse(ref.DatasetID); err != nil || ref.PlayerUID <= 0 {
			WriteErrorResponse(w, r, "invalid_references", "Invalid Player reference", nil, http.StatusBadRequest)
			return
		}
		if groups[ref.DatasetID] == nil {
			groups[ref.DatasetID] = map[int64]*referencedPlayer{}
		}
		groups[ref.DatasetID][ref.PlayerUID] = nil
	}
	for id, wanted := range groups {
		if r.Context().Err() != nil {
			return
		}
		if storage == nil {
			states[id] = "failed"
			continue
		}
		// Through the cache: decoding a whole save again for each request takes seconds, and one
		// that was just imported may not be in storage yet.
		players, currency, err := GetPlayerDataContext(r.Context(), id)
		if err != nil {
			states[id] = "failed"
			if datasetMissing(err) {
				states[id] = "expired"
			}
			continue
		}
		states[id] = "available"
		currencies[id] = currency
		for i := range players {
			if _, ok := wanted[players[i].UID]; ok {
				wanted[players[i].UID] = newReferencedPlayer(&players[i])
			}
		}
	}
	items := make([]resolvedPlayerReference, 0, len(request.References))
	for _, ref := range request.References {
		item := resolvedPlayerReference{PlayerRef: ref, State: states[ref.DatasetID], Player: groups[ref.DatasetID][ref.PlayerUID], CurrencySymbol: currencies[ref.DatasetID]}
		if item.State == "available" && item.Player == nil {
			item.State = "missing"
		}
		items = append(items, item)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
}
