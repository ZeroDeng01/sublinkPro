package dto

type AccessLogPageQuery struct {
	Page           int    `form:"page" binding:"omitempty,min=1,max=1000000"`
	PageSize       int    `form:"pageSize" binding:"omitempty,min=1,max=100"`
	Keyword        string `form:"keyword" binding:"max=128"`
	SortBy         string `form:"sortBy" binding:"omitempty,oneof=ip region count date"`
	SortOrder      string `form:"sortOrder" binding:"omitempty,oneof=asc desc"`
	IncludeUnknown bool   `form:"includeUnknown"`
}
