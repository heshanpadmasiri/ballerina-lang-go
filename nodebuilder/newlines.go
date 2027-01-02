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
	"strings"

	"github.com/ballerina-nutcracker/ballerina/cst"
)

var (
	newlineNormalizer        = strings.NewReplacer("\r\n", "\n", "\r", "\n")
	attributeSpaceNormalizer = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ")
)

// multilineText returns the text of a token that can have line ends in it, such as the text of a template. The
// specification says that the line ends of a source are normalized before it is parsed. The parser does not do that,
// because it would change the offsets, so it is done where the text becomes a value.
func (n *nodeBuilder) multilineText(token cst.Node) string {
	return normalizeNewlines(n.unit.Text(token))
}

// normalizeNewlines replaces each CR LF and each other CR by an LF.
func normalizeNewlines(text string) string {
	if strings.IndexByte(text, '\r') < 0 {
		return text
	}
	return newlineNormalizer.Replace(text)
}

// normalizeAttributeSpace replaces each line end and each tab by a space, as in the value of an XML attribute (XML 1.0
// §3.3.3).
func normalizeAttributeSpace(text string) string {
	if !strings.ContainsAny(text, "\r\n\t") {
		return text
	}
	return attributeSpaceNormalizer.Replace(text)
}
