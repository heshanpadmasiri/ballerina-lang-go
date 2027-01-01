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

package nodebuilder

import (
	"fmt"

	"github.com/ballerina-nutcracker/ballerina/cst"
)

// checkXMLContent reports where the content of an xml template is not well-formed XML, although it has the right
// tokens: an end tag that does not match its start tag.
func (n *nodeBuilder) checkXMLContent(content cst.Node) {
	for item := range n.unit.Elements(content) {
		if cst.TypeOf(item.Kind()) == cst.TypeXMLElementNode {
			n.checkXMLContent(cst.GetXMLElementContent(n.unit, item))
			n.checkXMLEndTag(cst.GetXMLStartTagName(n.unit, cst.GetXMLElementStartTag(n.unit, item)), cst.GetXMLElementEndTag(n.unit, item))
		}
	}
}

func (n *nodeBuilder) checkXMLEndTag(startName, endTag cst.Node) {
	endName := cst.GetXMLEndTagName(n.unit, endTag)
	start, end := n.xmlNameText(startName), n.xmlNameText(endName)
	if start != "" && end != "" && start != end { // a missing name already has an error
		n.cx.SyntaxError(fmt.Sprintf("xml end tag '%s' does not match start tag '%s'", end, start), n.getPosition(endName))
	}
}
