// Copyright (c) 2027, WSO2 LLC. (http://www.wso2.com).
//
// WSO2 LLC. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

//go:build handlecheck

package build

import "fmt"

// With the handlecheck build tag, a handle also carries the value that it stood for when it was made, and every read
// through the handle compares the entry with that value. A difference means that an edit changed an entry that the
// parser still reads through an older handle, and it ends the process. To check the inputs of the parser tests, run
//
//	go test -tags handlecheck ./cst/... ./parser/...

type checkData struct {
	val value
	// slot is one more than the word of kids the handle was read from, or 0.
	slot uint32
	set  bool
}

func (b *Builder) stamp(n TransientNode, slot uint32) TransientNode {
	n.check = checkData{val: b.view(n), slot: slot, set: true}
	n.check.val.ref = 0
	return n
}

func diverged(format string, args ...any) {
	panic("cst: " + fmt.Sprintf(format, args...)) //nolint:forbidigo // this build exists to find such a handle
}

func (b *Builder) verify(n TransientNode) {
	if !n.check.set {
		return
	}
	now := b.view(n)
	now.ref = 0
	if now != n.check.val {
		diverged("%s read: was %+v, is %+v", b.fileName, n.check.val, now)
	}
}

// verifyReplace compares the two decisions of Replace that depend on what a handle is with what
// they were for values: whether root is target, and which stored entry target names.
func (b *Builder) verifyReplace(root, target TransientNode) {
	same := root.check.val == target.check.val && root.check.slot == target.check.slot && root.check.set == target.check.set
	if same != (root.v == target.v) {
		diverged("%s Replace: root == target was %v, is %v", b.fileName, same, root.v == target.v)
	}
	if target.isStored() && target.ref() != 0 && target.check.slot != 0 && b.kids[target.check.slot-1] != target.ref() {
		diverged("%s Replace: the slot of target names another entry now", b.fileName)
	}
}
