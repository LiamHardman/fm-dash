package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"api/proto"

	"go.opentelemetry.io/otel/attribute"
)

// safeIntToInt32 safely converts int to int32, clamping to int32 range
func safeIntToInt32(value int) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}

// --- RoleOverallScore Conversion Functions ---

// ToProto converts a RoleOverallScore struct to protobuf format
func (r *RoleOverallScore) ToProto(ctx context.Context) (*proto.RoleOverallScore, error) {
	if r == nil {
		RecordError(ctx, ErrNilRoleOverallScore, "Cannot convert nil RoleOverallScore to protobuf",
			WithErrorCategory("validation"),
			WithSeverity("medium"))
		return nil, ErrNilRoleOverallScore
	}

	return &proto.RoleOverallScore{
		RoleName: r.RoleName,
		Score:    safeIntToInt32(r.Score),
	}, nil
}

// RoleOverallScoreFromProto converts a protobuf RoleOverallScore to our struct
func RoleOverallScoreFromProto(ctx context.Context, protoRole *proto.RoleOverallScore) (*RoleOverallScore, error) {
	ctx, span := StartSpanWithAttributes(ctx, "protobuf.conversion.role_overall_score_from_proto", []attribute.KeyValue{
		attribute.String("conversion.type", "role_overall_score"),
		attribute.String("conversion.direction", "from_protobuf"),
	})
	defer span.End()

	if protoRole == nil {
		RecordError(ctx, ErrNilProtobufRoleOverallScore, "Cannot convert nil protobuf RoleOverallScore",
			WithErrorCategory("validation"),
			WithSeverity("medium"))
		return nil, ErrNilProtobufRoleOverallScore
	}

	SetSpanAttributes(ctx,
		attribute.String("proto_role.name", protoRole.RoleName),
		attribute.Int("proto_role.score", int(protoRole.Score)),
	)

	logDebug(ctx, "Converting protobuf RoleOverallScore to struct",
		"proto_role_name", protoRole.RoleName,
		"proto_role_score", protoRole.Score,
		"conversion_type", "role_overall_score",
		"conversion_direction", "from_protobuf")

	role := &RoleOverallScore{
		RoleName: protoRole.RoleName,
		Score:    int(protoRole.Score),
	}

	logDebug(ctx, "Successfully converted protobuf RoleOverallScore to struct",
		"proto_role_name", protoRole.RoleName,
		"proto_role_score", protoRole.Score,
		"role_name", role.RoleName,
		"role_score", role.Score)

	return role, nil
}

// --- Player Conversion Functions ---

// ToProto converts a Player struct to protobuf format (optimized for frontend)
func (p *Player) ToProto(ctx context.Context) (*proto.Player, error) {
	if p == nil {
		RecordError(ctx, ErrNilPlayer, "Cannot convert nil Player to protobuf",
			WithErrorCategory("validation"),
			WithSeverity("medium"))
		return nil, ErrNilPlayer
	}

	// Position data
	parsedPositionsCopy := p.ParsedPositions
	shortPositionsCopy := p.ShortPositions
	positionGroupsCopy := p.PositionGroups

	// Include both FM attributes and performance statistics for calculations
	essentialAttributes := make(map[string]string)
	if p.HasRawAttrs() {
		// Include FM attributes for FIFA stat calculations
		fmAttrs := []string{"Acc", "Aer", "Agg", "Agi", "Ant", "Bal", "Bra", "Cmd", "Cmp", "Cnt", "Com", "Cor", "Cro", "Dec", "Det", "Dri", "Ecc", "Fin", "Fir", "Fla", "Fre", "Han", "Hea", "Jum", "Kic", "1v1", "L Th", "Ldr", "Lon", "Mar", "Nat", "OtB", "Pac", "Pas", "Pen", "Pos", "Pun", "Ref", "Sta", "Str", "TRO", "Tck", "Tea", "Tec", "Thr", "Vis", "Wor"}
		// Add FM attributes first
		for _, attr := range fmAttrs {
			if value, exists := p.RawAttr(attr); exists {
				essentialAttributes[attr] = value
			}
		}
		// Use the parser's complete statistic list so protobuf coverage cannot drift.
		for _, attr := range PerformanceStatKeys {
			if value, exists := p.RawAttr(attr); exists {
				essentialAttributes[attr] = value
			}
		}
	}

	var attributes map[string]string
	if p.RawAttrCount() > 0 {
		attributes = make(map[string]string, p.RawAttrCount())
		for key, value := range p.RawAttrs() {
			attributes[key] = value
		}
	}

	var numericAttributes map[string]int32
	if p.AttrCount() > 0 {
		numericAttributes = make(map[string]int32, p.AttrCount())
		for key, value := range p.Attrs() {
			numericAttributes[key] = safeIntToInt32(value)
		}
	}

	var performanceStatsNumeric map[string]float64
	if p.StatCount() > 0 {
		performanceStatsNumeric = make(map[string]float64, p.StatCount())
		for key, value := range p.Stats() {
			performanceStatsNumeric[key] = value
		}
	}

	var performancePercentiles map[string]*proto.PerformancePercentileMap
	if p.PercentileGroupCount() > 0 {
		performancePercentiles = make(map[string]*proto.PerformancePercentileMap, p.PercentileGroupCount())
		for category := range p.PercentileGroupNames() {
			protoPercentiles := &proto.PerformancePercentileMap{}
			if n := p.PercentileGroupLen(category); n > 0 {
				protoPercentiles.Percentiles = make(map[string]float64, n)
				for key, value := range p.PercentileGroup(category) {
					protoPercentiles.Percentiles[key] = value
				}
			}
			performancePercentiles[category] = protoPercentiles
		}
	}

	protoPlayer := &proto.Player{
		Uid:                 p.UID,
		Name:                p.Name,
		Position:            p.Position,
		Age:                 p.Age,
		Club:                p.Club,
		Division:            p.Division,
		TransferValue:       p.TransferValue,
		Wage:                p.Wage,
		Personality:         p.Personality,
		MediaHandling:       p.MediaHandling,
		Nationality:         p.Nationality,
		NationalityIso:      p.NationalityISO,
		NationalityFifaCode: p.NationalityFIFACode,
		AttributeMasked:     p.AttributeMasked,

		// Essential FIFA-style stats
		Pac:     safeIntToInt32(p.PAC),
		Sho:     safeIntToInt32(p.SHO),
		Pas:     safeIntToInt32(p.PAS),
		Dri:     safeIntToInt32(p.DRI),
		Def:     safeIntToInt32(p.DEF),
		Phy:     safeIntToInt32(p.PHY),
		Gk:      safeIntToInt32(p.GK),
		Div:     safeIntToInt32(p.DIV),
		Han:     safeIntToInt32(p.HAN),
		Ref:     safeIntToInt32(p.REF),
		Kic:     safeIntToInt32(p.KIC),
		Spd:     safeIntToInt32(p.SPD),
		Pos:     safeIntToInt32(p.POS),
		Overall: safeIntToInt32(p.Overall),

		// Position data
		ParsedPositions: parsedPositionsCopy,
		ShortPositions:  shortPositionsCopy,
		PositionGroups:  positionGroupsCopy,

		// Essential attributes only
		EssentialAttributes: essentialAttributes,
		Attributes:          attributes,
		NumericAttributes:   numericAttributes,

		PerformanceStatsNumeric: performanceStatsNumeric,
		PerformancePercentiles:  performancePercentiles,

		// Best role for display
		BestRoleOverall: p.BestRoleOverall,

		// Numeric values for sorting
		TransferValueAmount: p.TransferValueAmount,
		WageAmount:          p.WageAmount,

		// Moneyball Rating and Total Stats
		TotalStats: safeIntToInt32(p.TotalStats),
		Mbr:        safeIntToInt32(p.MBR),

		// Role-specific overall scores for tactical analysis
		RoleSpecificOveralls: func() []*proto.RoleOverallScore {
			protoRoleOveralls := make([]*proto.RoleOverallScore, 0, p.RoleOverallCount())
			for _, roleOverall := range p.RoleOveralls() {
				protoRoleOveralls = append(protoRoleOveralls, &proto.RoleOverallScore{
					RoleName: roleOverall.RoleName,
					Score:    int32(roleOverall.Score),
				})
			}
			return protoRoleOveralls
		}(),

		Ca:      safeIntToInt32(p.CA),
		BasedIn: p.BasedIn,

		SaveCa:           safeIntToInt32(p.SaveCA),
		Pa:               safeIntToInt32(p.PA),
		HiddenAttributes: hiddenAttributesToProto(p),
		Inf:              p.Inf,
		ContractEnd:      p.ContractEnd,
		ContractDays:     safeIntToInt32(p.ContractDays),
		Condition:        safeIntToInt32(p.Condition),
		Sharpness:        safeIntToInt32(p.Sharpness),
		TeamSlot:         safeIntToInt32(p.TeamSlot),

		ClubJoinDate:        p.ClubJoinDate,
		SecondNationalities: p.SecondNationalities,
	}

	return protoPlayer, nil
}

// PlayerFromProto converts a protobuf Player to the native struct
func PlayerFromProto(ctx context.Context, protoPlayer *proto.Player) (*Player, error) {
	return playerFromProto(ctx, protoPlayer, nil)
}

// playerFromProto converts one player; formats are the raw-text format rules of the Dataset
// being loaded (nil: defaultRawFormats).
func playerFromProto(ctx context.Context, protoPlayer *proto.Player, formats *rawFormats) (*Player, error) {
	ctx, span := StartSpanWithAttributes(ctx, "protobuf.conversion.player_from_proto", []attribute.KeyValue{
		attribute.String("conversion.type", "player"),
		attribute.String("conversion.direction", "from_protobuf"),
	})
	defer span.End()

	start := time.Now()

	if protoPlayer == nil {
		RecordError(ctx, ErrNilProtobufPlayer, "Cannot convert nil protobuf Player",
			WithErrorCategory("validation"),
			WithSeverity("medium"))
		return nil, ErrNilProtobufPlayer
	}

	SetSpanAttributes(ctx,
		attribute.Int64("player.uid", protoPlayer.GetUid()),
		attribute.String("player.name", protoPlayer.GetName()),
		attribute.String("player.position", protoPlayer.GetPosition()),
		attribute.String("player.club", protoPlayer.GetClub()),
	)

	logDebug(ctx, "Converting protobuf to Player (optimized)",
		"player_uid", protoPlayer.GetUid(),
		"player_name", protoPlayer.GetName(),
		"conversion_type", "player",
		"conversion_direction", "from_protobuf",
		"essential_attributes_count", len(protoPlayer.GetEssentialAttributes()))

	player := new(Player)
	attributeCount := fillPlayerFromProto(player, protoPlayer, formats)

	duration := time.Since(start)
	SetSpanAttributes(ctx,
		attribute.Float64("conversion.duration_ms", float64(duration.Nanoseconds())/1e6),
		attribute.Bool("conversion.success", true),
		attribute.Int("conversion.essential_attributes_count", attributeCount),
	)

	logDebug(ctx, "Protobuf Player conversion completed (optimized)",
		"player_uid", player.UID,
		"player_name", player.Name,
		"essential_attributes_count", attributeCount,
		"duration_ms", duration.Milliseconds())

	return player, nil
}

// fillPlayerFromProto sets *player from a protobuf Player, with no tracing or logging (the
// streaming legacy reader converts players by the hundred thousand), and returns the number of
// raw attributes. formats are the raw-text format rules of the Dataset being loaded (nil:
// defaultRawFormats).
func fillPlayerFromProto(player *Player, protoPlayer *proto.Player, formats *rawFormats) int {
	*player = Player{
		UID:                 protoPlayer.GetUid(),
		Name:                protoPlayer.GetName(),
		Position:            protoPlayer.GetPosition(),
		Age:                 protoPlayer.GetAge(),
		Club:                protoPlayer.GetClub(),
		Division:            protoPlayer.GetDivision(),
		TransferValue:       protoPlayer.GetTransferValue(),
		Wage:                protoPlayer.GetWage(),
		Personality:         protoPlayer.GetPersonality(),
		MediaHandling:       protoPlayer.GetMediaHandling(),
		Nationality:         protoPlayer.GetNationality(),
		NationalityISO:      protoPlayer.GetNationalityIso(),
		NationalityFIFACode: protoPlayer.GetNationalityFifaCode(),
		AttributeMasked:     protoPlayer.GetAttributeMasked(),
		ParsedPositions:     protoPlayer.GetParsedPositions(),
		ShortPositions:      protoPlayer.GetShortPositions(),
		PositionGroups:      protoPlayer.GetPositionGroups(),
		PAC:                 int(protoPlayer.GetPac()),
		SHO:                 int(protoPlayer.GetSho()),
		PAS:                 int(protoPlayer.GetPas()),
		DRI:                 int(protoPlayer.GetDri()),
		DEF:                 int(protoPlayer.GetDef()),
		PHY:                 int(protoPlayer.GetPhy()),
		GK:                  int(protoPlayer.GetGk()),
		DIV:                 int(protoPlayer.GetDiv()),
		HAN:                 int(protoPlayer.GetHan()),
		REF:                 int(protoPlayer.GetRef()),
		KIC:                 int(protoPlayer.GetKic()),
		SPD:                 int(protoPlayer.GetSpd()),
		POS:                 int(protoPlayer.GetPos()),
		Overall:             int(protoPlayer.GetOverall()),
		BestRoleOverall:     protoPlayer.GetBestRoleOverall(),
		TransferValueAmount: protoPlayer.GetTransferValueAmount(),
		WageAmount:          protoPlayer.GetWageAmount(),
		TotalStats:          int(protoPlayer.GetTotalStats()),
		MBR:                 int(protoPlayer.GetMbr()),

		// Role-specific overall scores for tactical analysis
		BasedIn: protoPlayer.GetBasedIn(),

		SaveCA: int(protoPlayer.GetSaveCa()),
		PA:     int(protoPlayer.GetPa()),
		Inf:    protoPlayer.GetInf(),

		ContractEnd:  protoPlayer.GetContractEnd(),
		ContractDays: int(protoPlayer.GetContractDays()),
		Condition:    int(protoPlayer.GetCondition()),
		Sharpness:    int(protoPlayer.GetSharpness()),
		TeamSlot:     int(protoPlayer.GetTeamSlot()),

		ClubJoinDate:        protoPlayer.GetClubJoinDate(),
		SecondNationalities: protoPlayer.GetSecondNationalities(),
	}.WithRoles(func() []RoleOverallScore {
		roleSpecificOveralls := make([]RoleOverallScore, 0, len(protoPlayer.GetRoleSpecificOveralls()))
		for _, protoRoleOverall := range protoPlayer.GetRoleSpecificOveralls() {
			roleSpecificOveralls = append(roleSpecificOveralls, RoleOverallScore{
				RoleName: protoRoleOverall.GetRoleName(),
				Score:    int(protoRoleOverall.GetScore()),
			})
		}
		return roleSpecificOveralls
	}())
	player.useRawFormats(formats)
	attributeCount := setPlayerDataFromProto(player, protoPlayer)

	// Use cached CA from protobuf
	player.CA = int(protoPlayer.GetCa())
	return attributeCount
}

// --- DatasetData Conversion Functions ---

// ToProto converts a PlayerDataWithCurrency struct to protobuf format
func (d *PlayerDataWithCurrency) ToProto(ctx context.Context) (*proto.DatasetData, error) {
	ctx, span := StartSpanWithAttributes(ctx, "protobuf.conversion.dataset_to_proto", []attribute.KeyValue{
		attribute.String("conversion.type", "dataset_data"),
		attribute.String("conversion.direction", "to_protobuf"),
	})
	defer span.End()

	start := time.Now()

	if d == nil {
		RecordError(ctx, ErrNilDatasetData, "Cannot convert nil DatasetData to protobuf",
			WithErrorCategory("validation"),
			WithSeverity("high"))
		return nil, ErrNilDatasetData
	}

	SetSpanAttributes(ctx,
		attribute.Int("dataset.player_count", len(d.Players)),
		attribute.String("dataset.currency_symbol", d.CurrencySymbol),
	)

	logDebug(ctx, "Converting DatasetData to protobuf",
		"player_count", len(d.Players),
		"conversion_type", "dataset_data",
		"conversion_direction", "to_protobuf",
		"currency_symbol", d.CurrencySymbol)

	protoPlayers := make([]*proto.Player, 0, len(d.Players))
	for i, player := range d.Players {
		protoPlayer, err := player.ToProto(ctx)
		if err != nil {
			logError(ctx, "Failed to convert player to protobuf",
				"error", err,
				"player_index", i,
				"player_uid", player.UID)
			return nil, fmt.Errorf("failed to convert player %d (UID: %d) to protobuf: %w", i, player.UID, err)
		}
		protoPlayers = append(protoPlayers, protoPlayer)
	}

	protoDataset := &proto.DatasetData{
		Players:        protoPlayers,
		CurrencySymbol: d.CurrencySymbol,
	}

	duration := time.Since(start)
	SetSpanAttributes(ctx,
		attribute.Float64("conversion.duration_ms", float64(duration.Nanoseconds())/1e6),
		attribute.Bool("conversion.success", true),
		attribute.Int("conversion.players_converted", len(protoPlayers)),
	)

	logDebug(ctx, "DatasetData conversion to protobuf completed",
		"player_count", len(protoPlayers),
		"currency_symbol", d.CurrencySymbol,
		"duration_ms", duration.Milliseconds())

	return protoDataset, nil
}

// DatasetDataFromProto converts a protobuf DatasetData to the native struct
func DatasetDataFromProto(ctx context.Context, protoDataset *proto.DatasetData) (*PlayerDataWithCurrency, error) {
	ctx, span := StartSpanWithAttributes(ctx, "protobuf.conversion.dataset_from_proto", []attribute.KeyValue{
		attribute.String("conversion.type", "dataset_data"),
		attribute.String("conversion.direction", "from_protobuf"),
	})
	defer span.End()

	start := time.Now()

	if protoDataset == nil {
		RecordError(ctx, ErrNilProtobufDatasetData, "Cannot convert nil protobuf DatasetData",
			WithErrorCategory("validation"),
			WithSeverity("high"))
		return nil, ErrNilProtobufDatasetData
	}

	SetSpanAttributes(ctx,
		attribute.Int("dataset.player_count", len(protoDataset.GetPlayers())),
		attribute.String("dataset.currency_symbol", protoDataset.GetCurrencySymbol()),
	)

	logDebug(ctx, "Converting protobuf to DatasetData",
		"player_count", len(protoDataset.GetPlayers()),
		"conversion_type", "dataset_data",
		"conversion_direction", "from_protobuf",
		"currency_symbol", protoDataset.GetCurrencySymbol())

	players := make([]Player, 0, len(protoDataset.GetPlayers()))
	formats := newRawFormats() // one Dataset: one set of raw-text format rules
	for i, protoPlayer := range protoDataset.GetPlayers() {
		player, err := playerFromProto(ctx, protoPlayer, formats)
		if err != nil {
			logError(ctx, "Failed to convert protobuf player",
				"error", err,
				"player_index", i,
				"player_uid", protoPlayer.GetUid())
			return nil, fmt.Errorf("failed to convert protobuf player %d (UID: %d): %w", i, protoPlayer.GetUid(), err)
		}
		players = append(players, *player)
	}

	dataset := &PlayerDataWithCurrency{
		Players:        players,
		CurrencySymbol: protoDataset.GetCurrencySymbol(),
	}

	duration := time.Since(start)
	SetSpanAttributes(ctx,
		attribute.Float64("conversion.duration_ms", float64(duration.Nanoseconds())/1e6),
		attribute.Bool("conversion.success", true),
		attribute.Int("conversion.players_converted", len(players)),
	)

	logDebug(ctx, "Protobuf DatasetData conversion completed",
		"player_count", len(players),
		"currency_symbol", dataset.CurrencySymbol,
		"duration_ms", duration.Milliseconds())

	return dataset, nil
}

// hiddenAttributesToProto copies a player's hidden attributes for the wire (nil when empty).
func hiddenAttributesToProto(p *Player) map[string]int32 {
	if p.HiddenCount() == 0 {
		return nil
	}
	out := make(map[string]int32, p.HiddenCount())
	for key, value := range p.HiddenAttrs() {
		out[key] = safeIntToInt32(value)
	}
	return out
}

// hiddenAttributesFromProto is the inverse of hiddenAttributesToProto.
// setPlayerDataFromProto fills the player's per-player data straight from the message, with no
// intermediate maps, and returns the number of raw attributes. An empty map in the message
// becomes absent storage (JSON null), as it always has.
func setPlayerDataFromProto(player *Player, pp *proto.Player) int {
	raw := pp.GetAttributes()
	if len(raw) == 0 {
		raw = pp.GetEssentialAttributes()
	}
	if len(raw) > 0 {
		player.InitRawAttrs(len(raw))
		for key, value := range raw {
			player.SetRawAttr(key, value)
		}
	}
	if attrs := pp.GetNumericAttributes(); len(attrs) > 0 {
		player.InitAttrs(len(attrs))
		for key, value := range attrs {
			player.SetAttr(key, int(value))
		}
	}
	if stats := pp.GetPerformanceStatsNumeric(); len(stats) > 0 {
		player.InitStats(len(stats))
		for key, value := range stats {
			player.SetStat(key, value)
		}
	}
	if groups := pp.GetPerformancePercentiles(); len(groups) > 0 {
		player.InitPercentiles()
		for group, percentiles := range groups {
			player.EnsurePercentileGroup(group)
			for key, value := range percentiles.GetPercentiles() {
				player.SetPercentile(group, key, value)
			}
		}
	}
	if hidden := pp.GetHiddenAttributes(); len(hidden) > 0 {
		player.InitHidden(len(hidden))
		for key, value := range hidden {
			player.SetHidden(key, int(value))
		}
	}
	player.compactStorage()
	return len(raw)
}
