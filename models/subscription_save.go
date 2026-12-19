package models

import (
	"context"
	"errors"
	"sync"
	"time"

	"sublink/database"

	"gorm.io/gorm"
)

var (
	ErrSubscriptionNameTaken = errors.New("subscription name already exists")
	ErrSubscriptionSelection = errors.New("a subscription requires at least one node, group, or airport")
	subscriptionSaveMu       sync.Mutex
)

// SubscriptionSelection contains the ordered resource IDs and group names.
// Nil fields leave the corresponding selection intact when editing.
type SubscriptionSelection struct {
	NodeIDs    []int
	Groups     []string
	AirportIDs []int
	ScriptIDs  []int
}

// SaveSubscription saves a Web form or a new subscription with its relationships.
func (sub *Subcription) SaveSubscription(ctx context.Context, selection SubscriptionSelection) error {
	updated, err := persistSubscription(ctx, *sub, sub.updateFields(), selection)
	if err == nil {
		*sub = updated
	}
	return err
}

// PatchSubscription changes the name and selection by stable ID.
func PatchSubscription(ctx context.Context, id int, name *string, selection SubscriptionSelection) (Subcription, error) {
	fields := map[string]any{}
	if name != nil {
		fields["name"] = *name
	}
	return persistSubscription(ctx, Subcription{ID: id}, fields, selection)
}

func persistSubscription(ctx context.Context, sub Subcription, fields map[string]any, selection SubscriptionSelection) (Subcription, error) {
	subscriptionSaveMu.Lock()
	defer subscriptionSaveMu.Unlock()

	var shareID int
	err := database.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		name, nameSupplied := fields["name"].(string)
		isNew := sub.ID == 0
		if !isNew {
			// Acquire a write lock before replacing relationships or reading the name.
			if err := tx.Model(&Subcription{}).Where("id = ?", sub.ID).UpdateColumn("id", gorm.Expr("id")).Error; err != nil {
				return err
			}
			if err := tx.First(&sub, sub.ID).Error; err != nil {
				return err
			}
		}
		if nameSupplied && (isNew || name != sub.Name) {
			var count int64
			if err := tx.Model(&Subcription{}).Where("name = ? AND id <> ?", name, sub.ID).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrSubscriptionNameTaken
			}
		}
		if isNew {
			if sub.CreateDate == "" {
				sub.CreateDate = time.Now().Format("2006-01-02 15:04:05")
			}
			if err := tx.Create(&sub).Error; err != nil {
				return err
			}
		} else if len(fields) > 0 {
			if err := tx.Model(&sub).Updates(fields).Error; err != nil {
				return err
			}
			if err := tx.First(&sub, sub.ID).Error; err != nil {
				return err
			}
		}
		if err := replaceSubscriptionSelection(tx, sub.ID, selection); err != nil {
			return err
		}
		selected, err := subscriptionHasSelection(tx, sub.ID)
		if err != nil {
			return err
		}
		if !selected {
			return ErrSubscriptionSelection
		}
		if isNew {
			share := newDefaultSubscriptionShare(sub)
			token, err := GenerateToken()
			if err != nil {
				return err
			}
			share.Token = token
			if err := tx.Create(share).Error; err != nil {
				return err
			}
			shareID = share.ID
		}
		return nil
	})
	if err != nil {
		return Subcription{}, err
	}

	subcriptionCache.Set(sub.ID, sub)
	if shareID > 0 {
		if _, err := refreshSubscriptionShareCache(shareID); err != nil {
			invalidateSubscriptionShareCache(shareID)
		}
	}
	return sub, nil
}

func replaceSubscriptionSelection(tx *gorm.DB, id int, selection SubscriptionSelection) error {
	if selection.NodeIDs != nil {
		rows := make([]SubcriptionNode, 0, len(selection.NodeIDs))
		for sort, nodeID := range selection.NodeIDs {
			rows = append(rows, SubcriptionNode{SubcriptionID: id, NodeID: nodeID, Sort: sort})
		}
		if err := replaceSelectionRows(tx, id, rows); err != nil {
			return err
		}
	}
	if selection.Groups != nil {
		rows := make([]SubcriptionGroup, 0, len(selection.Groups))
		for sort, name := range selection.Groups {
			if name != "" {
				rows = append(rows, SubcriptionGroup{SubcriptionID: id, GroupName: name, Sort: sort})
			}
		}
		if err := replaceSelectionRows(tx, id, rows); err != nil {
			return err
		}
	}
	if selection.AirportIDs != nil {
		if len(selection.AirportIDs) != 0 {
			var count int64
			if err := tx.Model(&Airport{}).Where("id IN ?", selection.AirportIDs).Count(&count).Error; err != nil {
				return err
			}
			if count != int64(len(selection.AirportIDs)) {
				return ErrSubscriptionSelection
			}
		}
		rows := make([]SubcriptionAirport, 0, len(selection.AirportIDs))
		for sort, airportID := range selection.AirportIDs {
			rows = append(rows, SubcriptionAirport{SubcriptionID: id, AirportID: airportID, Sort: sort})
		}
		if err := replaceSelectionRows(tx, id, rows); err != nil {
			return err
		}
	}
	if selection.ScriptIDs != nil {
		rows := make([]SubcriptionScript, 0, len(selection.ScriptIDs))
		for sort, scriptID := range selection.ScriptIDs {
			rows = append(rows, SubcriptionScript{SubcriptionID: id, ScriptID: scriptID, Sort: sort})
		}
		if err := replaceSelectionRows(tx, id, rows); err != nil {
			return err
		}
	}
	return nil
}

func replaceSelectionRows[T any](tx *gorm.DB, id int, rows []T) error {
	var row T
	if err := tx.Where("subcription_id = ?", id).Delete(&row).Error; err != nil {
		return err
	}
	if len(rows) != 0 {
		return tx.CreateInBatches(&rows, database.BatchSize).Error
	}
	return nil
}

func subscriptionHasSelection(tx *gorm.DB, id int) (bool, error) {
	for _, model := range []any{&SubcriptionNode{}, &SubcriptionGroup{}, &SubcriptionAirport{}} {
		var count int64
		if err := tx.Model(model).Where("subcription_id = ?", id).Count(&count).Error; err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}

// GetSubscriptionSelection returns the stored, ordered selection without
// fetching node links, script contents, or airport connection settings.
func GetSubscriptionSelection(ctx context.Context, id int) (SubscriptionSelection, error) {
	db := database.DB.WithContext(ctx)
	selection := SubscriptionSelection{NodeIDs: []int{}, Groups: []string{}, AirportIDs: []int{}, ScriptIDs: []int{}}
	if err := db.Model(&SubcriptionNode{}).Where("subcription_id = ?", id).Order("sort, node_id").Pluck("node_id", &selection.NodeIDs).Error; err != nil {
		return selection, err
	}
	if err := db.Model(&SubcriptionGroup{}).Where("subcription_id = ?", id).Order("sort, group_name").Pluck("group_name", &selection.Groups).Error; err != nil {
		return selection, err
	}
	if err := db.Model(&SubcriptionAirport{}).Where("subcription_id = ?", id).Order("sort, airport_id").Pluck("airport_id", &selection.AirportIDs).Error; err != nil {
		return selection, err
	}
	return selection, db.Model(&SubcriptionScript{}).Where("subcription_id = ?", id).Order("sort, script_id").Pluck("script_id", &selection.ScriptIDs).Error
}
