package channelintegration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/providers/loopa"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/ports/providers"
	"PROVIO/api/internal/ports/repositories"
)

func providersCred(grant loopa.StoreAuthGrant) providers.ShopCredential {
	return providers.ShopCredential{
		AccessToken:      grant.AccessToken,
		RefreshToken:     grant.RefreshToken,
		AccessExpiresAt:  grant.AccessExpiresAt,
		RefreshExpiresAt: grant.RefreshExpiresAt,
	}
}

func (s *Service) WithLoopaSupport(cfg loopa.PartnerAppConfig, repo LoopaRepository, testProv LoopaProvider) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loopaCfg = cfg
	s.loopaRepo = repo
	s.loopaProv = testProv
	return s
}

func (s *Service) HasLoopaSupport() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loopaRepo != nil
}

func (s *Service) serverLoopaBaseURL() string {
	s.mu.RLock()
	u := strings.TrimRight(strings.TrimSpace(s.loopaCfg.BaseURL), "/")
	s.mu.RUnlock()
	if u == "" {
		return loopa.DefaultPROVIOProviderURL
	}
	return u
}

func (s *Service) resolveLoopaConfig(ctx context.Context, sellerID string) (loopa.PartnerAppConfig, LoopaProvider, string, SellerLoopaConfig, error) {
	s.mu.RLock()
	baseCfg := s.loopaCfg
	testProv := s.loopaProv
	lRepo := s.loopaRepo
	s.mu.RUnlock()

	serverBaseURL := strings.TrimRight(strings.TrimSpace(baseCfg.BaseURL), "/")
	if serverBaseURL == "" {
		serverBaseURL = loopa.DefaultPROVIOProviderURL
	}
	if baseCfg.BaseURL == "" {
		baseCfg = loopa.NewPartnerAppConfig(serverBaseURL, loopa.DefaultPROVIOPartnerID, "")
	}

	if lRepo != nil && strings.TrimSpace(sellerID) != "" {
		dbCfg, found, err := lRepo.GetLoopaPartnerConfig(ctx, sellerID)
		if err != nil && !errors.Is(err, ErrCredentialStoreDisabled) {
			return loopa.PartnerAppConfig{}, nil, "", SellerLoopaConfig{}, err
		}
		if found {
			// Security (OWASP A10 / Anti-SSRF): provider_base_url is strictly locked to the
			// server environment variable (LOOPA_PROVIO_PROVIDER_URL), never tenant DB input.
			dbCfg.ProviderBaseURL = serverBaseURL
			merged := loopa.NewPartnerAppConfig(serverBaseURL, dbCfg.PartnerID, dbCfg.PartnerKey)
			if testProv != nil {
				return merged, testProv, "DATABASE", dbCfg, nil
			}
			if !merged.Configured() {
				return merged, nil, "DATABASE", dbCfg, nil
			}
			cli, err := loopa.NewPROVIOProviderClient(merged.BaseURL, merged.PartnerID, merged.PartnerKey(), nil)
			if err != nil {
				return merged, nil, "DATABASE", dbCfg, err
			}
			return merged, cli, "DATABASE", dbCfg, nil
		}
	}

	source := "UNCONFIGURED"
	var prov LoopaProvider = testProv
	if baseCfg.Configured() {
		source = "ENVIRONMENT"
		if prov == nil {
			if cli, err := loopa.NewPROVIOProviderClient(baseCfg.BaseURL, baseCfg.PartnerID, baseCfg.PartnerKey(), nil); err == nil {
				prov = cli
			}
		}
	}
	return baseCfg, prov, source, SellerLoopaConfig{}, nil
}

func (s *Service) LoopaConfigStatus(ctx context.Context, sellerID string) (LoopaConfigStatus, error) {
	cfg, prov, source, dbRec, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return LoopaConfigStatus{}, err
	}
	return LoopaConfigStatus{
		Configured:           cfg.Configured() && prov != nil,
		ConfigSource:         source,
		ProviderBaseURL:      cfg.BaseURL,
		PartnerID:            cfg.PartnerID,
		PartnerKeyConfigured: cfg.PartnerKey() != "",
		KeyVersion:           dbRec.KeyVersion,
		UpdatedAt:            dbRec.UpdatedAt,
	}, nil
}

func (s *Service) SaveLoopaConfig(ctx context.Context, in SaveLoopaConfigInput) (LoopaConfigStatus, error) {
	s.mu.RLock()
	lRepo := s.loopaRepo
	s.mu.RUnlock()
	if lRepo == nil {
		return LoopaConfigStatus{}, ErrCredentialStoreDisabled
	}

	in.SellerID = strings.TrimSpace(in.SellerID)
	if in.SellerID == "" {
		return LoopaConfigStatus{}, fmt.Errorf("%w: seller_id is required", ErrInvalidInput)
	}
	serverURL := s.serverLoopaBaseURL()

	// Security (SEC-01 / OWASP A10): validate any caller-supplied provider_base_url against
	// SSRF IP/CIDR blocklist & host allowlist AND reject attempts to override server env URL.
	if callerURL := strings.TrimRight(strings.TrimSpace(in.ProviderBaseURL), "/"); callerURL != "" {
		if err := s.validateGatewayURL(callerURL); err != nil {
			return LoopaConfigStatus{}, fmt.Errorf("%w: provider_base_url ditolak SSRF guard: %v", ErrInvalidInput, err)
		}
		if !strings.EqualFold(callerURL, serverURL) {
			return LoopaConfigStatus{}, fmt.Errorf("%w: provider_base_url dikunci ke LOOPA_PROVIO_PROVIDER_URL server (%s)", ErrInvalidInput, serverURL)
		}
	}

	in.ProviderBaseURL = serverURL
	if err := s.validateGatewayURL(in.ProviderBaseURL); err != nil {
		return LoopaConfigStatus{}, fmt.Errorf("%w: LOOPA_PROVIO_PROVIDER_URL melanggar kebijakan SSRF/allowlist: %v", ErrInvalidInput, err)
	}

	if strings.TrimSpace(in.PartnerID) == "" {
		in.PartnerID = loopa.DefaultPROVIOPartnerID
	}

	existing, found, err := lRepo.GetLoopaPartnerConfig(ctx, in.SellerID)
	if err != nil {
		return LoopaConfigStatus{}, err
	}
	hasKey := len(strings.TrimSpace(in.PartnerKey)) >= 16 || (found && len(existing.PartnerKey) >= 16)
	if !hasKey {
		return LoopaConfigStatus{}, fmt.Errorf("%w: Partner Key Loopa (minimal 16 karakter) wajib diisi", ErrInvalidInput)
	}

	if _, err := lRepo.SaveLoopaPartnerConfig(ctx, in); err != nil {
		return LoopaConfigStatus{}, err
	}
	return s.LoopaConfigStatus(ctx, in.SellerID)
}

func mapLoopaCategoryNode(n loopa.CategoryNode) repositories.CategoryNode {
	var pID, icon, color string
	if n.ParentID != nil {
		pID = strings.TrimSpace(*n.ParentID)
	}
	if n.Icon != nil {
		icon = strings.TrimSpace(*n.Icon)
	}
	if n.Color != nil {
		color = strings.TrimSpace(*n.Color)
	}
	subs := make([]repositories.CategoryNode, 0, len(n.Subcategories))
	for _, s := range n.Subcategories {
		subs = append(subs, mapLoopaCategoryNode(s))
	}
	return repositories.CategoryNode{
		ID:            strings.TrimSpace(n.ID),
		ParentID:      pID,
		Code:          strings.ToUpper(strings.TrimSpace(n.Code)),
		Name:          strings.TrimSpace(n.Name),
		Slug:          strings.TrimSpace(n.Slug),
		Icon:          icon,
		Color:         color,
		Level:         n.Level,
		SortOrder:     n.SortOrder,
		IsLeaf:        n.IsLeaf,
		IsActive:      n.IsActive,
		Subcategories: subs,
	}
}

func (s *Service) FetchLoopaCategoryTree(ctx context.Context, sellerID string) ([]repositories.CategoryNode, error) {
	cfg, prov, _, _, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	if !cfg.Configured() || prov == nil {
		return nil, ErrLoopaNotConfigured
	}
	raw, err := prov.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repositories.CategoryNode, 0, len(raw))
	for _, r := range raw {
		out = append(out, mapLoopaCategoryNode(r))
	}
	return out, nil
}

func (s *Service) ListAvailableLoopaStores(ctx context.Context, sellerID, query, ownerEmail string) ([]LoopaStoreChoice, error) {
	cfg, prov, _, _, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	if !cfg.Configured() || prov == nil {
		return nil, ErrLoopaNotConfigured
	}
	stores, err := prov.ListStores(ctx, query, ownerEmail, 50)
	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	lRepo := s.loopaRepo
	s.mu.RUnlock()

	globalOwners := map[string]string{}
	if lRepo != nil {
		if m, gErr := lRepo.ListGlobalChannelOwners(ctx, "LOOPA"); gErr == nil {
			globalOwners = m
		}
	}

	connectedByExtID := make(map[string]string)
	if accounts, aErr := s.repo.ListChannelAccounts(ctx, sellerID, ""); aErr == nil {
		for _, a := range accounts {
			if a.ChannelCode == "LOOPA" && a.ConnectionStatus == "CONNECTED" {
				connectedByExtID[strings.ToLower(strings.TrimSpace(a.ExternalShopID))] = a.SellerStoreCode
			}
		}
	}

	normEmail := strings.ToLower(strings.TrimSpace(ownerEmail))
	choices := make([]LoopaStoreChoice, 0, len(stores))
	for _, st := range stores {
		extKey := strings.ToLower(strings.TrimSpace(st.ID))
		// Multi-tenant isolation: never expose a Loopa store that is already owned/connected by another PROVIO seller!
		if ownerMID, taken := globalOwners[extKey]; taken && ownerMID != "" && !strings.EqualFold(ownerMID, sellerID) {
			continue
		}
		// Enforce Loopa seller email match when owner_email is present on the store record.
		if normEmail != "" && strings.TrimSpace(st.OwnerEmail) != "" && !strings.EqualFold(strings.TrimSpace(st.OwnerEmail), normEmail) {
			continue
		}
		storeCode, already := connectedByExtID[extKey]
		choices = append(choices, LoopaStoreChoice{
			ID:                 st.ID,
			Name:               st.Name,
			OwnerEmail:         st.OwnerEmail,
			DomainSlug:         st.DomainSlug,
			Location:           st.Location,
			Badge:              st.Badge,
			Status:             st.Status,
			RegisteredBusiness: st.RegisteredBusiness,
			ProductCount:       st.ProductCount,
			SKUCount:           st.SKUCount,
			TotalAvailable:     st.TotalAvailable,
			AlreadyConnected:   already,
			ConnectedStoreCode: storeCode,
		})
	}
	return choices, nil
}

func (s *Service) VerifyLoopaConnection(ctx context.Context, sellerID string) (LoopaVerificationResult, error) {
	cfg, prov, _, _, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return LoopaVerificationResult{}, err
	}
	res := LoopaVerificationResult{
		Configured:      cfg.Configured() && prov != nil,
		ProviderBaseURL: cfg.BaseURL,
		PartnerID:       cfg.PartnerID,
		GrantedScopes:   []string{},
		Upstreams:       []loopa.UpstreamHealth{},
		AvailableStores: []LoopaStoreChoice{},
	}
	if !res.Configured {
		res.Message = "Kredensial Partner Loopa (PROVIO-providers) belum dikonfigurasi."
		return res, nil
	}

	contract, err := prov.GetContractStatus(ctx)
	if err != nil {
		if errors.Is(err, loopa.ErrPartnerUnauthorized) {
			res.Reachable = true
			res.SignatureValid = false
			res.Message = fmt.Sprintf("Gateway Loopa PROVIO-providers terjangkau tetapi tanda tangan Partner ditolak: %v", err)
			return res, nil
		}
		res.Message = fmt.Sprintf("Gateway Loopa PROVIO-providers (%s) belum berjalan atau tidak terjangkau: %v", cfg.BaseURL, err)
		return res, nil
	}

	res.Reachable = true
	res.SignatureValid = true
	res.ContractVersion = contract.ContractVersion
	res.GrantedScopes = contract.GrantedScopes
	res.Upstreams = contract.Upstreams
	res.AllHealthy = contract.AllHealthy

	choices, storeErr := s.ListAvailableLoopaStores(ctx, sellerID, "", "")
	if storeErr == nil {
		res.AvailableStores = choices
	}

	if res.AllHealthy {
		res.Message = fmt.Sprintf("Terhubung ke Loopa PROVIO-providers (%s) — seluruh upstream sehat, %d toko Loopa ditemukan.",
			contract.ContractVersion, len(res.AvailableStores))
	} else {
		res.Message = fmt.Sprintf("Signature valid pada PROVIO-providers (%s), namun sebagian upstream Loopa belum aktif.",
			contract.ContractVersion)
	}
	return res, nil
}

type ConnectLoopaResult struct {
	Account ChannelAccountView `json:"account"`
	Sync    SyncSummary        `json:"sync"`
}

func (s *Service) ConnectLoopaStore(ctx context.Context, sellerID, sellerStoreID, loopaStoreID, ownerEmail string) (ConnectLoopaResult, error) {
	s.mu.RLock()
	lRepo := s.loopaRepo
	s.mu.RUnlock()
	if lRepo == nil {
		return ConnectLoopaResult{}, ErrCredentialStoreDisabled
	}

	sellerID = strings.TrimSpace(sellerID)
	sellerStoreID = strings.TrimSpace(sellerStoreID)
	loopaStoreID = strings.TrimSpace(loopaStoreID)
	if sellerID == "" || sellerStoreID == "" || loopaStoreID == "" {
		return ConnectLoopaResult{}, fmt.Errorf("%w: seller_store_id dan loopa_store_id wajib dipilih", ErrInvalidInput)
	}

	// Multi-tenant guard: forbid connecting a Loopa store already owned by another PROVIO seller.
	if owners, oErr := lRepo.ListGlobalChannelOwners(ctx, "LOOPA"); oErr == nil {
		if ownerMID, taken := owners[strings.ToLower(loopaStoreID)]; taken && ownerMID != "" && !strings.EqualFold(ownerMID, sellerID) {
			return ConnectLoopaResult{}, ErrShopAlreadyConnected
		}
	}

	// Enforce 1-to-1 Store parity: 1 PROVIO Seller Store -> at most 1 connected Loopa Store.
	if existingAccounts, aErr := s.repo.ListChannelAccounts(ctx, sellerID, sellerStoreID); aErr == nil {
		for _, a := range existingAccounts {
			if a.ChannelCode == "LOOPA" && a.ConnectionStatus == "CONNECTED" && !strings.EqualFold(strings.TrimSpace(a.ExternalShopID), loopaStoreID) {
				return ConnectLoopaResult{}, fmt.Errorf("%w: Store PROVIO ini sudah terhubung ke toko Loopa '%s'. Buat Store PROVIO baru untuk menghubungkan toko Loopa tambahan.", ErrInvalidInput, a.ShopName)
			}
		}
	}

	// If ownerEmail is provided, verify the Loopa store belongs to that seller email when exposed.
	if em := strings.TrimSpace(ownerEmail); em != "" {
		if stores, sErr := s.ListAvailableLoopaStores(ctx, sellerID, "", em); sErr == nil {
			for _, st := range stores {
				if strings.EqualFold(st.ID, loopaStoreID) && st.OwnerEmail != "" && !strings.EqualFold(st.OwnerEmail, em) {
					return ConnectLoopaResult{}, fmt.Errorf("%w: toko Loopa ini terdaftar atas email seller lain (%s), bukan %s", ErrInvalidInput, st.OwnerEmail, em)
				}
			}
		}
	}

	if _, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, sellerStoreID); err != nil {
		return ConnectLoopaResult{}, err
	}

	cfg, prov, _, _, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return ConnectLoopaResult{}, err
	}
	if !cfg.Configured() || prov == nil {
		return ConnectLoopaResult{}, ErrLoopaNotConfigured
	}

	grant, err := prov.AuthorizeStore(ctx, loopaStoreID)
	if err != nil {
		if errors.Is(err, loopa.ErrLoopaStoreNotFound) {
			return ConnectLoopaResult{}, fmt.Errorf("%w: toko Loopa %s tidak ditemukan", ErrInvalidInput, loopaStoreID)
		}
		if errors.Is(err, loopa.ErrLoopaStoreInactive) {
			return ConnectLoopaResult{}, ErrStoreInactive
		}
		return ConnectLoopaResult{}, err
	}

	acc, err := lRepo.UpsertConnectedLoopaAccount(ctx, ConnectLoopaParams{
		SellerID:           sellerID,
		SellerStoreID:      sellerStoreID,
		LoopaStoreID:       grant.StoreID,
		StoreName:          grant.StoreName,
		DomainSlug:         grant.DomainSlug,
		AccessToken:        grant.AccessToken,
		RefreshToken:       grant.RefreshToken,
		AccessExpiresAt:    grant.AccessExpiresAt,
		RefreshExpiresAt:   grant.RefreshExpiresAt,
		GrantedPermissions: grant.GrantedScopes,
	})
	if err != nil {
		return ConnectLoopaResult{}, err
	}

	// Perform immediate initial Catalog + Stock + Order sync from Loopa!
	syncSum, syncErr := s.SyncLoopaAccount(ctx, sellerID, acc.ID)
	if syncErr != nil {
		syncSum = SyncSummary{
			ChannelAccountID: acc.ID,
			ShopName:         acc.ShopName,
			Warnings:         []string{syncErr.Error()},
			SyncedAt:         s.now(),
		}
	} else {
		// Refresh account view so LastSyncedAt is populated in response.
		if refreshed, lErr := s.repo.ListChannelAccounts(ctx, sellerID, sellerStoreID); lErr == nil {
			for _, item := range refreshed {
				if item.ID == acc.ID {
					acc = item
					break
				}
			}
		}
	}

	return ConnectLoopaResult{
		Account: acc,
		Sync:    syncSum,
	}, nil
}

func mapLoopaOrderStatus(status, paymentStatus, fulfillmentStatus string) string {
	f := strings.ToUpper(strings.TrimSpace(fulfillmentStatus))
	p := strings.ToUpper(strings.TrimSpace(paymentStatus))
	st := strings.ToUpper(strings.TrimSpace(status))
	switch {
	case f == "CANCELLED" || st == "CANCELLED":
		return "CANCELLED"
	case f == "RETURNED" || st == "REFUNDED" || p == "REFUNDED":
		return "TO_RETURN"
	case f == "COMPLETED" || st == "COMPLETED":
		return "COMPLETED"
	case f == "SHIPPED" || f == "DELIVERED" || st == "SHIPPED" || st == "DELIVERED":
		return "SHIPPED"
	case f == "PACKING" || st == "PROCESSING":
		return "PROCESSED"
	case f == "CONFIRMED" || st == "PAID" || p == "PAID":
		return "READY_TO_SHIP"
	default:
		return "UNPAID"
	}
}

func (s *Service) SyncLoopaAccount(ctx context.Context, sellerID, channelAccountID string) (SyncSummary, error) {
	s.mu.RLock()
	lRepo := s.loopaRepo
	s.mu.RUnlock()
	if lRepo == nil {
		return SyncSummary{}, ErrCredentialStoreDisabled
	}

	sellerID = strings.TrimSpace(sellerID)
	channelAccountID = strings.TrimSpace(channelAccountID)
	if sellerID == "" || channelAccountID == "" {
		return SyncSummary{}, fmt.Errorf("%w: seller_id and channel_account_id are required", ErrInvalidInput)
	}

	cfg, prov, _, _, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return SyncSummary{}, err
	}
	if !cfg.Configured() || prov == nil {
		return SyncSummary{}, ErrLoopaNotConfigured
	}

	acc, err := lRepo.GetLoopaAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return SyncSummary{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
	if err != nil {
		return SyncSummary{}, err
	}

	now := s.now()
	if !cred.AccessExpiresAt.IsZero() && cred.AccessExpiresAt.Before(now.Add(5*time.Minute)) && cred.RefreshToken != "" {
		if grant, refErr := prov.RefreshStoreToken(ctx, acc.LoopaStoreID, cred.RefreshToken); refErr == nil {
			_ = s.repo.SaveShopCredential(ctx, sellerID, acc.IntegrationStoreID, providersCred(grant))
			cred.AccessToken = grant.AccessToken
		}
	}

	summary := SyncSummary{
		ChannelAccountID: acc.ChannelAccountID,
		ShopName:         acc.StoreName,
		Warnings:         []string{},
	}

	// 1. Pull Authoritative Catalog + Inventory Ledger from Loopa catalog-service via PROVIO-providers
	snap, err := prov.GetStoreCatalog(ctx, acc.LoopaStoreID, cred.AccessToken)
	if err != nil {
		return summary, fmt.Errorf("fetch loopa catalog: %w", err)
	}

	productsIn := make([]SyncedLoopaProductInput, 0, len(snap.Products))
	for _, p := range snap.Products {
		if len(p.SKUs) == 0 {
			continue
		}
		prodIn := SyncedLoopaProductInput{
			ProductID:   p.ID,
			ProductName: p.Name,
			ParentSKU:   p.ParentSKU,
			BrandName:   p.Brand,
			Category:    p.Category,
			WeightGrams: p.WeightGrams,
			ImageURL:    p.ImageURL,
			Status:      p.Status,
			Variants:    make([]SyncedLoopaVariantInput, 0, len(p.SKUs)),
		}
		for _, sku := range p.SKUs {
			orig := sku.ComparePrice
			if orig <= 0 {
				orig = sku.Price
			}
			prodIn.Variants = append(prodIn.Variants, SyncedLoopaVariantInput{
				SKUID:        sku.ID,
				SKUCode:      sku.SKUCode,
				VariantName:  sku.SKUName,
				Price:        sku.Price,
				ComparePrice: orig,
				WeightGrams:  sku.WeightGrams,
				OnHand:       max(0, sku.Stock.OnHand),
				Reserved:     max(0, sku.Stock.Reserved),
				Available:    max(0, sku.Stock.Available),
				Damaged:      max(0, sku.Stock.DamagedQuantity),
				Quarantined:  max(0, sku.Stock.QuarantineQuantity),
				ImageURL:     sku.ImageURL,
			})
		}
		productsIn = append(productsIn, prodIn)
	}

	if len(productsIn) > 0 {
		pCnt, vCnt, upErr := lRepo.UpsertSyncedLoopaCatalog(
			ctx, sellerID, acc.SellerStoreID, acc.ChannelAccountID, acc.IntegrationStoreID, productsIn,
		)
		if upErr != nil {
			return summary, fmt.Errorf("persist loopa catalog: %w", upErr)
		}
		summary.ProductsSynced = pCnt
		summary.VariantsSynced = vCnt
	}

	// 2. Pull Store Orders from Loopa commerce-service via PROVIO-providers
	ordersSynced, ordersErr := s.syncLoopaOrders(ctx, lRepo, prov, sellerID, acc, cred.AccessToken)
	if ordersErr != nil {
		summary.Warnings = append(summary.Warnings, fmt.Sprintf("loopa orders warning: %v", ordersErr))
	} else {
		summary.OrdersSynced = ordersSynced
	}

	_ = s.repo.TouchChannelSynced(ctx, sellerID, acc.ChannelAccountID, acc.IntegrationStoreID)
	summary.SyncedAt = s.now()
	return summary, nil
}

func (s *Service) syncLoopaOrders(
	ctx context.Context,
	repo LoopaRepository,
	prov LoopaProvider,
	sellerID string,
	acc StoredLoopaAccount,
	accessToken string,
) (int, error) {
	loopaOrders, err := prov.ListStoreOrders(ctx, acc.LoopaStoreID, accessToken)
	if err != nil {
		return 0, fmt.Errorf("fetch loopa orders: %w", err)
	}
	if len(loopaOrders) == 0 {
		return 0, nil
	}

	ordersIn := make([]SyncedLoopaOrderInput, 0, len(loopaOrders))
	for _, lo := range loopaOrders {
		sn := strings.TrimSpace(lo.StoreOrderNumber)
		if sn == "" {
			sn = strings.TrimSpace(lo.OrderNumber)
		}
		if sn == "" {
			sn = lo.ID
		}
		rawJSON, _ := json.Marshal(lo)
		items := make([]SyncedLoopaOrderItemInput, 0, len(lo.Items))
		for _, it := range lo.Items {
			effQty := it.Quantity - it.CancelledQuantity
			if effQty <= 0 {
				effQty = max(1, it.Quantity)
			}
			items = append(items, SyncedLoopaOrderItemInput{
				ProductID:     it.ProductID,
				SKUID:         it.SKUID,
				SKUCode:       it.SKUCode,
				ProductName:   it.ProductName,
				VariantName:   it.VariantName,
				Quantity:      effQty,
				OriginalPrice: it.UnitPrice,
				DealPrice:     it.UnitPrice,
			})
		}
		ordersIn = append(ordersIn, SyncedLoopaOrderInput{
			ExternalOrderSN:    sn,
			ExternalStatus:     lo.Status,
			CanonicalStatus:    mapLoopaOrderStatus(lo.Status, lo.PaymentStatus, lo.FulfillmentStatus),
			OrderDate:          lo.CreatedAt,
			ExternalUpdateTime: lo.UpdatedAt,
			BuyerPaidAmount:    lo.TotalAmount,
			BuyerMasked:        maskBuyerUsername(lo.RecipientName),
			ShippingFee:        lo.ShippingCost,
			SellerDiscount:     lo.ProductDiscount + lo.VoucherDiscount,
			RawPayload:         rawJSON,
			Items:              items,
		})
	}

	count, err := repo.UpsertSyncedLoopaOrders(ctx, sellerID, acc.SellerStoreID, acc.ChannelAccountID, ordersIn)
	if err != nil {
		return 0, fmt.Errorf("persist loopa orders: %w", err)
	}
	return count, nil
}

// SyncLoopaOrdersOnly is used by the realtime poller so frequent order checks do
// not also pull the full catalog and inventory snapshot on every tick.
func (s *Service) SyncLoopaOrdersOnly(ctx context.Context, sellerID, channelAccountID string) (int, error) {
	s.mu.RLock()
	lRepo := s.loopaRepo
	s.mu.RUnlock()
	if lRepo == nil {
		return 0, ErrCredentialStoreDisabled
	}

	sellerID = strings.TrimSpace(sellerID)
	channelAccountID = strings.TrimSpace(channelAccountID)
	if sellerID == "" || channelAccountID == "" {
		return 0, fmt.Errorf("%w: seller_id and channel_account_id are required", ErrInvalidInput)
	}

	cfg, prov, _, _, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return 0, err
	}
	if !cfg.Configured() || prov == nil {
		return 0, ErrLoopaNotConfigured
	}

	acc, err := lRepo.GetLoopaAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return 0, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
	if err != nil {
		return 0, err
	}
	if !cred.AccessExpiresAt.IsZero() && cred.AccessExpiresAt.Before(s.now().Add(5*time.Minute)) && cred.RefreshToken != "" {
		if grant, refreshErr := prov.RefreshStoreToken(ctx, acc.LoopaStoreID, cred.RefreshToken); refreshErr == nil {
			_ = s.repo.SaveShopCredential(ctx, sellerID, acc.IntegrationStoreID, providersCred(grant))
			cred.AccessToken = grant.AccessToken
		}
	}

	return s.syncLoopaOrders(ctx, lRepo, prov, sellerID, acc, cred.AccessToken)
}

// SyncConnectedOrdersRealtime pulls the latest 24h orders from all connected Shopee & Loopa accounts
// for a merchant so Unified Orders stays near-realtime even without external webhook tunnels.
func (s *Service) SyncConnectedOrdersRealtime(ctx context.Context, sellerID string) int {
	sellerID = strings.TrimSpace(sellerID)
	if sellerID == "" || !s.integrationEnabled() {
		return 0
	}
	totalOrders := 0
	// 1. Shopee: orders changed since the last poll (update_time), any age.
	if n, err := s.SyncShopeeOrdersIncremental(ctx, sellerID); err == nil {
		totalOrders += n
	} else if err != ErrNotConfigured {
		s.logger.Warn("shopee incremental order poll failed", "seller_id", sellerID, "err", err)
	}

	// 2. Loopa connected accounts
	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return totalOrders
	}
	for _, acc := range accounts {
		if acc.ConnectionStatus != "CONNECTED" {
			continue
		}
		switch acc.ChannelCode {
		case "LOOPA":
			if count, lErr := s.SyncLoopaOrdersOnly(ctx, sellerID, acc.ID); lErr == nil {
				totalOrders += count
			} else if s.logger != nil {
				s.logger.Warn("loopa incremental order poll failed", "seller_id", sellerID, "account_id", acc.ID, "err", lErr)
			}
		case "SHOPIFY":
			// 3. Shopify: orders updated since the account checkpoint (T1.3).
			if count, sErr := s.SyncShopifyOrdersIncremental(ctx, sellerID, acc.ID); sErr == nil {
				totalOrders += count
			} else if s.logger != nil {
				s.logger.Warn("shopify incremental order poll failed", "seller_id", sellerID, "account_id", acc.ID, "err", sErr)
			}
		}
	}
	return totalOrders
}

func (s *Service) PushLoopaStock(ctx context.Context, sellerID, channelAccountID, skuID string, quantity int) error {
	s.mu.RLock()
	lRepo := s.loopaRepo
	s.mu.RUnlock()
	if lRepo == nil {
		return ErrCredentialStoreDisabled
	}
	if quantity < 0 {
		return fmt.Errorf("%w: quantity tidak boleh negatif", ErrInvalidInput)
	}
	cfg, prov, _, _, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return err
	}
	if !cfg.Configured() || prov == nil {
		return ErrLoopaNotConfigured
	}
	acc, err := lRepo.GetLoopaAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
	if err != nil {
		return err
	}
	return prov.UpdateSKUStock(ctx, acc.LoopaStoreID, skuID, quantity, "PROVIO_OMNICHANNEL_PUSH", cred.AccessToken)
}

func (s *Service) BuildLiveShopeeClient(ctx context.Context, sellerID, channelAccountID string) (*shopee.Client, shopee.ShopAuth, error) {
	cfg, _, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return nil, shopee.ShopAuth{}, err
	}
	if !cfg.Configured() {
		return nil, shopee.ShopAuth{}, ErrNotConfigured
	}
	acc, err := s.repo.GetShopeeAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, shopee.ShopAuth{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
	if err != nil {
		return nil, shopee.ShopAuth{}, err
	}
	now := s.now()
	if !cred.AccessExpiresAt.IsZero() && cred.AccessExpiresAt.Before(now.Add(2*time.Minute)) && cred.RefreshToken != "" {
		if _, refErr := s.RefreshShopeeToken(ctx, sellerID, channelAccountID); refErr == nil {
			if fresh, gErr := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID); gErr == nil {
				cred = fresh
			}
		}
	}
	signer, err := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey())
	if err != nil {
		return nil, shopee.ShopAuth{}, err
	}
	cli, err := shopee.NewClient(cfg.ActiveBaseURL(), nil, signer)
	if err != nil {
		return nil, shopee.ShopAuth{}, err
	}
	return cli, shopee.ShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}, nil
}

func (s *Service) BuildLiveLoopaClient(ctx context.Context, sellerID, channelAccountID string) (*loopa.PROVIOProviderClient, string, providers.ShopCredential, error) {
	s.mu.RLock()
	lRepo := s.loopaRepo
	s.mu.RUnlock()
	if lRepo == nil {
		return nil, "", providers.ShopCredential{}, ErrCredentialStoreDisabled
	}
	cfg, _, _, _, err := s.resolveLoopaConfig(ctx, sellerID)
	if err != nil {
		return nil, "", providers.ShopCredential{}, err
	}
	if !cfg.Configured() {
		return nil, "", providers.ShopCredential{}, ErrLoopaNotConfigured
	}
	acc, err := lRepo.GetLoopaAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, "", providers.ShopCredential{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
	if err != nil {
		return nil, "", providers.ShopCredential{}, err
	}
	cli, err := loopa.NewPROVIOProviderClient(cfg.BaseURL, cfg.PartnerID, cfg.PartnerKey(), nil)
	if err != nil {
		return nil, "", providers.ShopCredential{}, err
	}
	return cli, acc.LoopaStoreID, cred, nil
}
