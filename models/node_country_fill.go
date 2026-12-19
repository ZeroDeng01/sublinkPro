package models

import (
	"slices"

	"sublink/database"

	"gorm.io/gorm"
)

type NodeCountryFillResult struct {
	Total   int `json:"total"`
	Updated int `json:"updated"`
}

// FillNodeCountries applies the saved naming rules to matching nodes as one transaction.
func FillNodeCountries(airportID int, onlyEmpty bool) (NodeCountryFillResult, error) {
	query := database.DB.Model(&Node{}).Select("id", "name", "link_country")
	if airportID > 0 {
		query = query.Where("source_id = ?", airportID)
	}
	if onlyEmpty {
		query = query.Where("(link_country IS NULL OR link_country = '')")
	}
	var nodes []Node
	if err := query.Find(&nodes).Error; err != nil {
		return NodeCountryFillResult{}, err
	}
	result := NodeCountryFillResult{Total: len(nodes)}
	byCountry := make(map[string][]int)
	for _, node := range nodes {
		country := ParseCountryFromNodeName(node.Name)
		if country != "" && country != node.LinkCountry {
			byCountry[country] = append(byCountry[country], node.ID)
			result.Updated++
		}
	}
	err := database.WithTransaction(func(tx *gorm.DB) error {
		for country, ids := range byCountry {
			for batch := range slices.Chunk(ids, 500) {
				if err := tx.Model(&Node{}).Where("id IN ?", batch).Update("link_country", country).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return NodeCountryFillResult{}, err
	}
	for country, ids := range byCountry {
		for _, id := range ids {
			if cached, ok := nodeCache.Get(id); ok {
				cached.LinkCountry = country
				nodeCache.Set(id, cached)
			}
		}
	}
	return result, nil
}
