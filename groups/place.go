package groups

import (
	"path"

	"github.com/wolfgarnet/goreview/review"
)

// Change is a change of the review a group holds.
type Change struct {
	File  *review.File
	Index int
}

// Node is a group placed on a review: its changes as they are now.
type Node struct {
	Group *Group
	// Parent is nil for a group at the top.
	Parent   *Node
	Children []*Node
	Changes  []Change
	// Depth is 1 at the top.
	Depth int
}

// Place puts a set's groups on a review. A change the set names that the
// review no longer has is left out, a group left empty is dropped, and
// changes no group holds go to a last group, Ungrouped.
func Place(set Set, reviewed *review.Review) []*Node {
	available := map[Ref][]Change{}
	for _, file := range reviewed.Files {
		for index, change := range file.Changes {
			ref := Ref{Path: file.Diff.Path(), ID: change.ID}
			available[ref] = append(available[ref], Change{File: file, Index: index})
		}
	}
	var nodes []*Node
	var ungrouped *Node
	for _, group := range set.Groups {
		node := place(group, nil, 1, available)
		if node == nil {
			continue
		}
		if group.Title == UngroupedTitle && node.Children == nil {
			ungrouped = node
			continue
		}
		nodes = append(nodes, node)
	}
	var left []Change
	for _, file := range reviewed.Files {
		for index, change := range file.Changes {
			ref := Ref{Path: file.Diff.Path(), ID: change.ID}
			for _, waiting := range available[ref] {
				if waiting.File == file && waiting.Index == index {
					left = append(left, waiting)
				}
			}
		}
	}
	if len(left) > 0 {
		if ungrouped == nil {
			ungrouped = &Node{Group: &Group{Title: UngroupedTitle}, Depth: 1}
		}
		ungrouped.Changes = append(ungrouped.Changes, left...)
	}
	if ungrouped != nil {
		nodes = append(nodes, ungrouped)
	}
	return nodes
}

func place(group *Group, parent *Node, depth int, available map[Ref][]Change) *Node {
	node := &Node{Group: group, Parent: parent, Depth: depth}
	for _, child := range group.Groups {
		if made := place(child, node, depth+1, available); made != nil {
			node.Children = append(node.Children, made)
		}
	}
	for _, ref := range group.Changes {
		if waiting := available[ref]; len(waiting) > 0 {
			node.Changes = append(node.Changes, waiting[0])
			available[ref] = waiting[1:]
		}
	}
	if len(node.Children) == 0 && len(node.Changes) == 0 {
		return nil
	}
	return node
}

// All is every change in the node and under it, in order.
func (node *Node) All() []Change {
	all := append([]Change(nil), node.Changes...)
	for _, child := range node.Children {
		all = append(all, child.All()...)
	}
	return all
}

// Lines is how many lines the node's changes add and remove, all the
// way down.
func (node *Node) Lines() (added int, removed int) {
	for _, change := range node.All() {
		counted := change.File.Changes[change.Index]
		added += counted.Added
		removed += counted.Removed
	}
	return added, removed
}

// Progress is how many of the node's changes are checked, of all.
func (node *Node) Progress() (int, int) {
	checked := 0
	all := node.All()
	for _, change := range all {
		if change.File.Checked[change.Index] {
			checked++
		}
	}
	return checked, len(all)
}

// ByFolder groups a review's changes without an agent: a group per folder,
// in it a group per file.
func ByFolder(reviewed *review.Review) Set {
	var set Set
	folders := map[string]*Group{}
	for _, file := range reviewed.Files {
		if len(file.Changes) == 0 {
			continue
		}
		filePath := file.Diff.Path()
		folder := path.Dir(filePath)
		title := folder + "/"
		if folder == "." {
			title = "(top folder)"
		}
		group := folders[folder]
		if group == nil {
			group = &Group{Title: title}
			folders[folder] = group
			set.Groups = append(set.Groups, group)
		}
		fileGroup := &Group{Title: path.Base(filePath)}
		for _, change := range file.Changes {
			fileGroup.Changes = append(fileGroup.Changes, Ref{Path: filePath, ID: change.ID})
		}
		group.Groups = append(group.Groups, fileGroup)
	}
	return set
}
