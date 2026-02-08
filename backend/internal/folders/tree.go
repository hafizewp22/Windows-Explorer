package folders

func BuildTree(all []Folder) []FolderNode {
	childrenByParent := make(map[int64][]Folder)
	var roots []Folder

	for _, f := range all {
		if f.ParentID == nil {
			roots = append(roots, f)
			continue
		}
		childrenByParent[*f.ParentID] = append(childrenByParent[*f.ParentID], f)
	}

	var build func(f Folder) FolderNode
	build = func(f Folder) FolderNode {
		kids := childrenByParent[f.ID]
		node := FolderNode{ID: f.ID, Name: f.Name, OwnerID: f.OwnerID, Color: f.Color, Children: make([]FolderNode, 0)}
		if len(kids) == 0 {
			return node
		}
		node.Children = make([]FolderNode, 0, len(kids))
		for _, k := range kids {
			node.Children = append(node.Children, build(k))
		}
		return node
	}

	tree := make([]FolderNode, 0, len(roots))
	for _, r := range roots {
		tree = append(tree, build(r))
	}
	return tree
}
