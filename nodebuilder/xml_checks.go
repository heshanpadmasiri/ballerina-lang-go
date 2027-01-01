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
	"maps"
	"strings"

	"github.com/ballerina-nutcracker/ballerina/cst"
	"github.com/ballerina-nutcracker/ballerina/values"
)

// checkXMLContent reports where the content of an xml template is not well-formed XML, although it has the right
// tokens: an end tag that does not match its start tag, an attribute that a tag has twice, a namespace declaration that
// is not allowed, a reserved processing instruction, and a `]]>` in a text. namespaces has the namespace of each prefix
// that an element around the content declares.
func (n *nodeBuilder) checkXMLContent(content cst.Node, namespaces map[string]string) {
	for item := range n.unit.Elements(content) {
		switch cst.TypeOf(item.Kind()) {
		case cst.TypeXMLElementNode:
			start := cst.GetXMLElementStartTag(n.unit, item)
			inner := n.checkXMLAttributes(cst.GetXMLStartTagAttributes(n.unit, start), namespaces)
			n.checkXMLContent(cst.GetXMLElementContent(n.unit, item), inner)
			n.checkXMLEndTag(cst.GetXMLStartTagName(n.unit, start), cst.GetXMLElementEndTag(n.unit, item))
		case cst.TypeXMLEmptyElementNode:
			n.checkXMLAttributes(cst.GetXMLEmptyElementAttributes(n.unit, item), namespaces)
		case cst.TypeXMLProcessingInstruction:
			target := cst.GetXMLProcessingInstructionTarget(n.unit, item)
			if strings.EqualFold(n.xmlNameText(target), "xml") {
				n.cx.SyntaxError("reserved xml processing instruction target", n.getPosition(target))
			}
		case cst.TypeXMLTextNode:
			text := cst.GetXMLTextContent(n.unit, item)
			if i := strings.Index(n.unit.Text(text), "]]>"); i >= 0 {
				start := n.unit.TextRange(text).StartOffset + i
				n.cx.SyntaxError("']]>' is not allowed in xml text", n.locationOf(cst.TextRange{StartOffset: start, EndOffset: start + len("]]>")}))
			}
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

// checkXMLAttributes checks the attributes of one tag. It returns the namespaces for the content of the element.
func (n *nodeBuilder) checkXMLAttributes(attributes cst.Node, namespaces map[string]string) map[string]string {
	if n.unit.Len(attributes) == 0 {
		return namespaces
	}
	declared, copied := namespaces, false
	for attribute := range n.unit.Elements(attributes) {
		name := n.xmlNameText(cst.GetXMLAttributeAttributeName(n.unit, attribute))
		if !isXMLTemplateXMLNSName(name) {
			continue
		}
		prefix, local := splitXMLTemplateName(name)
		if prefix == "" {
			local = ""
		}
		if !copied { // the parent and its other children must not see the declaration
			declared, copied = make(map[string]string, len(namespaces)+1), true
			maps.Copy(declared, namespaces)
		}
		delete(declared, local) // the namespace is unknown if the declaration has an error
		uri, ok := n.xmlNamespaceURI(cst.GetXMLAttributeValue(n.unit, attribute))
		if !ok {
			continue
		}
		if local != "" && uri == "" {
			n.cx.SemanticError("XML namespace URI cannot be empty", n.getPosition(attribute))
			continue
		}
		if err := values.ValidateNamespaceBinding(local, uri); err != nil {
			n.cx.SemanticError(err.Error(), n.getPosition(attribute))
			continue
		}
		declared[local] = uri
	}
	n.checkXMLAttributeSpacing(attributes)
	seen := make(map[string]struct{}, n.unit.Len(attributes))
	for attribute := range n.unit.Elements(attributes) {
		name := n.xmlNameText(cst.GetXMLAttributeAttributeName(n.unit, attribute))
		if name == "" {
			continue
		}
		if prefix, local := splitXMLTemplateName(name); prefix != "" {
			if uri, ok := declared[prefix]; ok {
				name = values.ExpandedXMLName(uri, local)
			}
		}
		if _, ok := seen[name]; ok {
			n.cx.SemanticError(fmt.Sprintf("duplicate xml attribute '%s'", name), n.getPosition(attribute))
		}
		seen[name] = struct{}{}
	}
	return declared
}

func (n *nodeBuilder) checkXMLAttributeSpacing(attributes cst.Node) {
	end := -1
	for attribute := range n.unit.Elements(attributes) {
		textRange := n.unit.TextRange(attribute)
		if textRange.StartOffset == end && !attribute.HasDiagnostics() {
			n.cx.SyntaxError("missing whitespace before xml attribute", n.getPosition(attribute))
		}
		end = textRange.EndOffset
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
		uri += expandXMLReferences(n.unit.Text(item), normalizeAttributeSpace, func(int, int) {})
	}
	return uri, true
}
