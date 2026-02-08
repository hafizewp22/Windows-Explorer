package trash

type FolderItem struct {
	ID        int64  `json:"id"`
	ParentID  *int64 `json:"parentId"`
	Name      string `json:"name"`
	DeletedAt string `json:"deletedAt"`
	DeletedBy *int64 `json:"deletedBy"`
}

type FileItem struct {
	ID        int64  `json:"id"`
	FolderID  int64  `json:"folderId"`
	Name      string `json:"name"`
	MimeType  string `json:"mimeType"`
	SizeBytes int64  `json:"sizeBytes"`
	DeletedAt string `json:"deletedAt"`
	DeletedBy *int64 `json:"deletedBy"`
}

type Response struct {
	Folders []FolderItem `json:"folders"`
	Files   []FileItem   `json:"files"`
}
