package dto

// CreateRoleRequest represents the request to create a new role
type CreateRoleRequest struct {
	Name       string   `json:"name" binding:"required,min=2,max=50"`
	Permissions []string `json:"permissions" binding:"required,min=1"`
}

// UpdateRoleRequest represents the request to update an existing role
type UpdateRoleRequest struct {
	Name       *string   `json:"name" binding:"omitempty,min=2,max=50"`
	Permissions *[]string `json:"permissions" binding:"omitempty,min=1"`
}
