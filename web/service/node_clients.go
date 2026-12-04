package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/xray"
	"gorm.io/gorm"
)

// NodeClientSettingsForSync carries only clients managed by this master. Native
// sing-box users keep policy in accounts, so include that policy in the common
// client payload rather than sending a native users array with no quota/subId.
func NodeClientSettingsForSync(inbound *model.Inbound) (string, error) {
	entries, ok := parseSettingsClients(inbound.Settings)
	if !ok {
		return "", fmt.Errorf("inbound %d has invalid client settings", inbound.Id)
	}
	for i, entry := range entries {
		entry = cloneStringMap(entry)
		if isSingboxInbound(inbound) {
			accounts := &AccountService{}
			account, err := accounts.GetAccountByEmail(stringValue(entry["email"]))
			if err != nil {
				return "", err
			}
			if account == nil {
				return "", fmt.Errorf("inbound %d has a user without an account", inbound.Id)
			}
			var membership model.AccountInbound
			if err := database.GetDB().Where("account_id = ? AND inbound_id = ?", account.Id, inbound.Id).First(&membership).Error; err != nil {
				return "", err
			}
			common := *inbound
			common.Core = "xray"
			if isSingboxProtocol(common.Protocol) {
				common.Protocol = model.Trojan // shadowtls also uses the password credential.
			}
			entry = renderClientEntry(account, &membership, &common, entry)
		}
		delete(entry, singboxRawUserKey)
		entries[i] = entry
	}
	if entries == nil {
		entries = []map[string]any{}
	}
	encoded, err := json.Marshal(map[string]any{"clients": entries})
	return string(encoded), err
}

// mergeNodeClients updates only the posted clients. All unmentioned clients and
// all inbound-level settings belong to the node and remain intact.
func mergeNodeClients(inbound *model.Inbound, settings, clientID string) (string, error) {
	entries, ok := parseSettingsClients(settings)
	if !ok {
		return "", fmt.Errorf("invalid node client payload")
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(inbound.Settings), &root); err != nil || root == nil {
		return "", fmt.Errorf("inbound %d has invalid settings", inbound.Id)
	}
	field, emailField := "clients", "email"
	if isSingboxInbound(inbound) {
		field, emailField = "users", "name"
	}
	list, ok := root[field].([]any)
	if !ok {
		return "", fmt.Errorf("inbound %d has no %s array", inbound.Id, field)
	}
	seen := map[string]bool{}
	for _, posted := range entries {
		email := strings.TrimSpace(stringValue(posted["email"]))
		if err := ValidateClientEmail(email); err != nil {
			return "", err
		}
		if seen[accountKey(email)] {
			return "", fmt.Errorf("duplicate client in node payload")
		}
		seen[accountKey(email)] = true
		match := -1
		for i, item := range list {
			entry, valid := item.(map[string]any)
			if !valid {
				return "", fmt.Errorf("invalid stored node client")
			}
			identityEntry := entry
			if field == "users" {
				identityEntry = singboxEntryForRawUser(inbound.Protocol, entry)
			}
			key := clientIdentityKey(inbound.Protocol)
			if sameEmail(stringValue(entry[emailField]), email) ||
				(clientID != "" && stringValue(identityEntry[key]) == clientID) {
				if match >= 0 {
					return "", fmt.Errorf("ambiguous node client")
				}
				match = i
			}
		}
		updated := map[string]any{}
		if match >= 0 {
			updated = cloneStringMap(list[match].(map[string]any))
		}
		if field == "users" {
			if raw := singboxRawUser(posted); raw != nil {
				for key, value := range raw {
					updated[key] = value
				}
			}
			account := newAccountFromEntry(posted)
			overwriteAccountCredential(account, posted, inbound.Protocol)
			var err error
			updated, err = renderSingboxUser(account, &model.AccountInbound{Flow: stringValue(posted["flow"])}, inbound,
				map[string]any{singboxRawUserKey: updated})
			if err != nil {
				return "", err
			}
		} else {
			for key, value := range posted {
				updated[key] = value
			}
			updated["email"] = email
		}
		if match >= 0 {
			list[match] = updated
		} else {
			list = append(list, updated)
		}
	}
	root[field] = list
	encoded, err := json.Marshal(root)
	return string(encoded), err
}

// MergeNodeInboundUpdate keeps independent node clients during a master-side
// edit of the inbound definition (TLS, transport, remark, etc.).
func MergeNodeInboundUpdate(stored, posted *model.Inbound) (string, error) {
	settings, err := mergeNodeClients(stored, posted.Settings, "")
	if err != nil {
		return "", err
	}
	var merged, requested map[string]any
	if err := json.Unmarshal([]byte(settings), &merged); err != nil {
		return "", err
	}
	if err := json.Unmarshal([]byte(posted.Settings), &requested); err != nil || requested == nil {
		return "", fmt.Errorf("invalid node inbound settings")
	}
	for key, value := range requested {
		if key != "clients" && key != "users" {
			merged[key] = value
		}
	}
	encoded, err := json.Marshal(merged)
	return string(encoded), err
}

// FilterNodeInboundClients prevents a full node response from importing users
// the master did not author, including after a whole-inbound save.
func FilterNodeInboundClients(accepted, managed string) (string, error) {
	entries, ok := parseSettingsClients(managed)
	if !ok {
		return "", fmt.Errorf("invalid master client settings")
	}
	wanted := map[string]bool{}
	for _, entry := range entries {
		wanted[accountKey(stringValue(entry["email"]))] = true
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(accepted), &root); err != nil || root == nil {
		return "", fmt.Errorf("invalid node client response")
	}
	for _, field := range []string{"clients", "users"} {
		list, exists := root[field].([]any)
		if !exists {
			continue
		}
		filtered := []any{}
		for _, value := range list {
			entry, ok := value.(map[string]any)
			if !ok {
				return "", fmt.Errorf("invalid node client response entry")
			}
			nameField := "email"
			if field == "users" {
				nameField = "name"
			}
			if wanted[accountKey(stringValue(entry[nameField]))] {
				filtered = append(filtered, value)
			}
		}
		root[field] = filtered
	}
	encoded, err := json.Marshal(root)
	return string(encoded), err
}

// WriteNodeClientMirror updates storage only. Calling Add/UpdateInboundClient on
// a mirror would also hot-add the node's client into the MASTER's running core.
func (s *InboundService) WriteNodeClientMirror(data *model.Inbound, clientID string) error {
	return database.GetDB().Transaction(func(tx *gorm.DB) error {
		var stored model.Inbound
		if err := tx.First(&stored, data.Id).Error; err != nil {
			return err
		}
		if stored.NodeID == nil || stored.RemoteId == nil || *stored.RemoteId <= 0 {
			return fmt.Errorf("inbound %d is not a mapped node inbound", data.Id)
		}
		oldEmail := ""
		if clientID != "" {
			clients, err := s.GetClients(&stored)
			if err != nil {
				return err
			}
			for _, client := range clients {
				if clientIdentity(stored.Protocol, client) == clientID {
					oldEmail = client.Email
					break
				}
			}
			if oldEmail == "" {
				return fmt.Errorf("master mirror client not found")
			}
		}
		settings, err := mergeNodeClients(&stored, data.Settings, clientID)
		if err != nil {
			return err
		}
		if err := tx.Model(&stored).Update("settings", settings).Error; err != nil {
			return err
		}
		entries, _ := parseSettingsClients(data.Settings)
		for _, entry := range entries {
			newEmail := strings.TrimSpace(stringValue(entry["email"]))
			if oldEmail != "" && oldEmail != newEmail {
				if err := tx.Model(&xray.ClientTraffic{}).Where("email = ?", oldEmail).Update("email", newEmail).Error; err != nil {
					return err
				}
				if err := s.UpdateClientIPs(tx, oldEmail, newEmail); err != nil {
					return err
				}
			}
			account := newAccountFromEntry(entry)
			if isSingboxInbound(&stored) {
				policyEntry := cloneStringMap(entry)
				if oldEmail != "" {
					// The controller carries the account rename across all its
					// memberships after this write; do not create a second account.
					policyEntry["email"] = oldEmail
				}
				account, err = (&AccountService{}).upsertAccountFromEntry(tx, policyEntry, &stored)
				if err != nil {
					return err
				}
				account.Email = newEmail
			}
			if err := ensureSingboxTrafficRow(tx, account, &stored); err != nil {
				return err
			}
			if err := syncSingboxTrafficPolicy(tx, account); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *InboundService) DeleteNodeClientMirror(inboundID int, email string) error {
	return database.GetDB().Transaction(func(tx *gorm.DB) error {
		var stored model.Inbound
		if err := tx.First(&stored, inboundID).Error; err != nil {
			return err
		}
		if stored.NodeID == nil {
			return fmt.Errorf("inbound %d is not a node mirror", inboundID)
		}
		settings, _, err := removeAccountFromInbound(&stored, email)
		if err != nil {
			return err
		}
		if err := tx.Model(&stored).Update("settings", settings).Error; err != nil {
			return err
		}
		if err := s.dropClientDataIfUnserved(tx, inboundID, email); err != nil {
			return err
		}
		return (&AccountService{}).SyncInboundAccounts(tx, inboundID)
	})
}

// UpsertNodeClients is the receiving side of a master-initiated client sync.
// Repeated syncs update by email instead of trying to add existing users again.
// Actual provisioning still goes through InboundService's existing core switcher.
func (s *InboundService) UpsertNodeClients(data *model.Inbound) (bool, error) {
	var root map[string]any
	if err := json.Unmarshal([]byte(data.Settings), &root); err != nil {
		return false, fmt.Errorf("invalid node client payload")
	}
	raw, hasClients := root["clients"].([]any)
	if !hasClients {
		var hasUsers bool
		raw, hasUsers = root["users"].([]any)
		if !hasUsers {
			return false, fmt.Errorf("node client payload requires a clients or users array")
		}
	}
	for _, item := range raw {
		if _, ok := item.(map[string]any); !ok {
			return false, fmt.Errorf("node client entry must be an object")
		}
	}
	entries, ok := parseSettingsClients(data.Settings)
	if !ok {
		return false, fmt.Errorf("invalid node client payload")
	}
	target, err := s.GetInbound(data.Id)
	if err != nil {
		return false, err
	}
	if target.NodeID != nil || isVpnProtocol(target.Protocol) {
		return false, fmt.Errorf("node client target must be a local native inbound")
	}
	// Validate the whole batch before the first write. Idempotent upsert does
	// not make malformed or internally duplicated client entries acceptable.
	seen := map[string]bool{}
	for _, entry := range entries {
		key := accountKey(stringValue(entry["email"]))
		if seen[key] {
			return false, fmt.Errorf("duplicate client in node payload")
		}
		seen[key] = true
	}
	validationData, err := json.Marshal(map[string]any{"clients": entries})
	if err != nil {
		return false, err
	}
	clients, err := s.GetClients(&model.Inbound{Settings: string(validationData)})
	if err != nil {
		return false, err
	}
	if err := validateClientIdentities(target.Protocol, clients); err != nil {
		return false, err
	}
	if err := validateClientLimits(clients); err != nil {
		return false, err
	}
	for _, client := range clients {
		if clientIdentity(target.Protocol, client) == "" {
			return false, fmt.Errorf("empty client ID")
		}
	}
	needRestart := false
	for _, entry := range entries {
		stored, err := s.GetInbound(data.Id)
		if err != nil {
			return needRestart, err
		}
		if stored.NodeID != nil || isVpnProtocol(stored.Protocol) {
			return needRestart, fmt.Errorf("node client target must be a local native inbound")
		}
		delete(entry, singboxRawUserKey)
		blob, err := json.Marshal(map[string]any{"clients": []any{entry}})
		if err != nil {
			return needRestart, err
		}
		payload := &model.Inbound{Id: data.Id, Settings: string(blob)}
		clients, err := s.GetClients(stored)
		if err != nil {
			return needRestart, err
		}
		matched := false
		for _, client := range clients {
			if !sameEmail(client.Email, stringValue(entry["email"])) {
				continue
			}
			matched = true
			restart, err := s.UpdateInboundClient(payload, clientIdentity(stored.Protocol, client))
			needRestart = needRestart || restart
			if err != nil {
				return needRestart, err
			}
			break
		}
		if !matched {
			// A same-email account may exist on another inbound of this node.
			// Make that intentional membership visible to the existing inbound
			// writer, then merge onto the exact requested inbound, never by tag.
			var others []*model.Inbound
			if err := database.GetDB().Where("node_id IS NULL AND id <> ?", stored.Id).Find(&others).Error; err != nil {
				return needRestart, err
			}
			existing := false
			for _, other := range others {
				otherClients, err := s.GetClients(other)
				if err != nil {
					return needRestart, err
				}
				for _, client := range otherClients {
					if sameEmail(client.Email, stringValue(entry["email"])) {
						existing = true
						if err := (&AccountService{}).SyncInboundAccounts(database.GetDB(), other.Id); err != nil {
							return needRestart, err
						}
						break
					}
				}
			}
			var restart bool
			if existing {
				stored.Settings, err = mergeNodeClients(stored, payload.Settings, "")
				if err == nil {
					_, restart, err = s.UpdateInbound(stored)
				}
				if err == nil && isSingboxInbound(stored) {
					// Native users do not carry account policy in their JSON.
					clientList, _ := s.GetClients(stored)
					for _, client := range clientList {
						if sameEmail(client.Email, stringValue(entry["email"])) {
							var again bool
							again, err = s.UpdateInboundClient(payload, clientIdentity(stored.Protocol, client))
							restart = restart || again
							break
						}
					}
				}
			} else {
				restart, err = s.AddInboundClient(payload)
			}
			needRestart = needRestart || restart
			if err != nil {
				return needRestart, err
			}
		}
		if err := (&AccountService{}).SyncInboundAccounts(database.GetDB(), data.Id); err != nil {
			return needRestart, err
		}
	}
	return needRestart, nil
}

// SyncNodeClientIdentity changes only UUID/subId of existing same-email users.
// A node-only user is never returned to or created on the master.
func (s *InboundService) SyncNodeClientIdentity(email, uuid, subID string) (bool, error) {
	email = strings.TrimSpace(email)
	if err := ValidateClientEmail(email); err != nil {
		return false, err
	}
	if err := ValidateClientSubID(subID); err != nil {
		return false, err
	}
	var inbounds []*model.Inbound
	if err := database.GetDB().Where("node_id IS NULL").Find(&inbounds).Error; err != nil {
		return false, err
	}
	needRestart := false
	for _, inbound := range inbounds {
		// A previous native sing-box update may have projected the shared
		// account onto other memberships; never address a stale credential.
		var err error
		inbound, err = s.GetInbound(inbound.Id)
		if err != nil {
			return needRestart, err
		}
		if isVpnProtocol(inbound.Protocol) {
			continue
		}
		storedEntries, ok := parseSettingsClients(inbound.Settings)
		if !ok {
			return needRestart, fmt.Errorf("inbound %d has invalid settings", inbound.Id)
		}
		matched := false
		for _, entry := range storedEntries {
			matched = matched || sameEmail(stringValue(entry["email"]), email)
		}
		if !matched {
			continue
		}
		if err := (&AccountService{}).SyncInboundAccounts(database.GetDB(), inbound.Id); err != nil {
			return needRestart, err
		}
		settings, err := NodeClientSettingsForSync(inbound)
		if err != nil {
			return needRestart, err
		}
		entries, _ := parseSettingsClients(settings)
		for _, entry := range entries {
			if !sameEmail(stringValue(entry["email"]), email) {
				continue
			}
			oldID := stringValue(entry[clientIdentityKey(inbound.Protocol)])
			usesUUID := inbound.Protocol == model.VLESS || inbound.Protocol == model.VMESS || inbound.Protocol == model.TUIC
			if stringValue(entry["subId"]) == subID && (!usesUUID || uuid == "" || stringValue(entry["id"]) == uuid) {
				continue
			}
			if usesUUID && uuid != "" {
				entry["id"] = uuid
			}
			entry["subId"] = subID
			blob, _ := json.Marshal(map[string]any{"clients": []any{entry}})
			restart, err := s.UpdateInboundClient(&model.Inbound{Id: inbound.Id, Settings: string(blob)}, oldID)
			needRestart = needRestart || restart
			if err != nil {
				return needRestart, err
			}
			if err := (&AccountService{}).SyncInboundAccounts(database.GetDB(), inbound.Id); err != nil {
				return needRestart, err
			}
			// sing-box stores subId on the account, not in native users.
			if err := database.GetDB().Model(&model.Account{}).Where("LOWER(TRIM(email)) = ?", accountKey(email)).Update("sub_id", subID).Error; err != nil {
				return needRestart, err
			}
		}
	}
	return needRestart, nil
}
