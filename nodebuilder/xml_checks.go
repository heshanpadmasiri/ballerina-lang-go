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
	"github.com/ballerina-nutcracker/ballerina/values"
)

// checkXMLContent reports where the content of an xml template is not well-formed XML, although it has the right
// tokens: an end tag that does not match its start tag, and a namespace declaration that is not allowed.
func (n *nodeBuilder) checkXMLContent(content cst.Node) {
	for item := range n.unit.Elements(content) {
		switch cst.TypeOf(item.Kind()) {
		case cst.TypeXMLElementNode:
			start := cst.GetXMLElementStartTag(n.unit, item)
			n.checkXMLNamespaces(cst.GetXMLStartTagAttributes(n.unit, start))
			n.checkXMLContent(cst.GetXMLElementContent(n.unit, item))
			n.checkXMLEndTag(cst.GetXMLStartTagName(n.unit, start), cst.GetXMLElementEndTag(n.unit, item))
		case cst.TypeXMLEmptyElementNode:
			n.checkXMLNamespaces(cst.GetXMLEmptyElementAttributes(n.unit, item))
		default:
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

// checkXMLNamespaces checks the attributes of one tag that declare a namespace.
func (n *nodeBuilder) checkXMLNamespaces(attributes cst.Node) {
	for attribute := range n.unit.Elements(attributes) {
		name := n.xmlNameText(cst.GetXMLAttributeAttributeName(n.unit, attribute))
		if !isXMLTemplateXMLNSName(name) {
			continue
		}
		uri, ok := n.xmlNamespaceURI(cst.GetXMLAttributeValue(n.unit, attribute))
		if !ok {
			continue
		}
		prefix, local := splitXMLTemplateName(name)
		if prefix == "" {
			local = ""
		}
		if local != "" && uri == "" {
			n.cx.SemanticError("XML namespace URI cannot be empty", n.getPosition(attribute))
			continue
		}
		if err := values.ValidateNamespaceBinding(local, uri); err != nil {
			n.cx.SemanticError(err.Error(), n.getPosition(attribute))
		}
	}
}

// xmlNamespaceURI returns the value of an attribute that declares a namespace. ok is false if it has a syntax error or
// an interpolation, which is an error there. Both are reported elsewhere, as are invalid references.
func (n *nodeBuilder) xmlNamespaceURI(value cst.Node) (uri string, ok bool) {
	if value.HasDiagnostics() {
		return "", false
	}
	for item := range n.unit.Elements(cst.GetXMLAttributeValueValue(n.unit, value)) {
		if !item.IsToken() {
			return "", false
		}
		uri += expandXMLReferences(n.unit.Text(item), func(int, int) {})
	}
	return uri, true
}
