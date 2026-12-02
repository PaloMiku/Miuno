/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

// The contexts that the upstream backend loads into the cache of the reader
// of the documents of the linked data, before it asks the other instances for
// them.
//
// The upstream backend holds them in the constant `PRELOADED_CONTEXTS` of the
// file `packages/backend/src/core/activitypub/misc/contexts.ts`, and it writes
// them out of the file of the service of the reader of the documents of the
// linked data.
//
// The port writes them out of the same file, and it keeps them in the same
// form, because the reader of the documents of the linked data expands them
// and the expansion of them must be the same on both sides.
//
// Source: packages/backend/src/core/activitypub/misc/contexts.ts

var preloadedIDV1 = map[string]any{
	"@context": map[string]any{
		"id":       "@id",
		"type":     "@type",
		"cred":     "https://w3id.org/credentials#",
		"dc":       "http://purl.org/dc/terms/",
		"identity": "https://w3id.org/identity#",
		"perm":     "https://w3id.org/permissions#",
		"ps":       "https://w3id.org/payswarm#",
		"rdf":      "http://www.w3.org/1999/02/22-rdf-syntax-ns#",
		"rdfs":     "http://www.w3.org/2000/01/rdf-schema#",
		"sec":      "https://w3id.org/security#",
		"schema":   "http://schema.org/",
		"xsd":      "http://www.w3.org/2001/XMLSchema#",
		"Group":    "https://www.w3.org/ns/activitystreams#Group",
		"claim": map[string]any{
			"@id":   "cred:claim",
			"@type": "@id",
		},
		"credential": map[string]any{
			"@id":   "cred:credential",
			"@type": "@id",
		},
		"issued": map[string]any{
			"@id":   "cred:issued",
			"@type": "xsd:dateTime",
		},
		"issuer": map[string]any{
			"@id":   "cred:issuer",
			"@type": "@id",
		},
		"recipient": map[string]any{
			"@id":   "cred:recipient",
			"@type": "@id",
		},
		"Credential":                 "cred:Credential",
		"CryptographicKeyCredential": "cred:CryptographicKeyCredential",
		"about": map[string]any{
			"@id":   "schema:about",
			"@type": "@id",
		},
		"address": map[string]any{
			"@id":   "schema:address",
			"@type": "@id",
		},
		"addressCountry":  "schema:addressCountry",
		"addressLocality": "schema:addressLocality",
		"addressRegion":   "schema:addressRegion",
		"comment":         "rdfs:comment",
		"created": map[string]any{
			"@id":   "dc:created",
			"@type": "xsd:dateTime",
		},
		"creator": map[string]any{
			"@id":   "dc:creator",
			"@type": "@id",
		},
		"description": "schema:description",
		"email":       "schema:email",
		"familyName":  "schema:familyName",
		"givenName":   "schema:givenName",
		"image": map[string]any{
			"@id":   "schema:image",
			"@type": "@id",
		},
		"label":         "rdfs:label",
		"name":          "schema:name",
		"postalCode":    "schema:postalCode",
		"streetAddress": "schema:streetAddress",
		"title":         "dc:title",
		"url": map[string]any{
			"@id":   "schema:url",
			"@type": "@id",
		},
		"Person":        "schema:Person",
		"PostalAddress": "schema:PostalAddress",
		"Organization":  "schema:Organization",
		"identityService": map[string]any{
			"@id":   "identity:identityService",
			"@type": "@id",
		},
		"idp": map[string]any{
			"@id":   "identity:idp",
			"@type": "@id",
		},
		"Identity":         "identity:Identity",
		"paymentProcessor": "ps:processor",
		"preferences": map[string]any{
			"@id":   "ps:preferences",
			"@type": "@vocab",
		},
		"cipherAlgorithm": "sec:cipherAlgorithm",
		"cipherData":      "sec:cipherData",
		"cipherKey":       "sec:cipherKey",
		"digestAlgorithm": "sec:digestAlgorithm",
		"digestValue":     "sec:digestValue",
		"domain":          "sec:domain",
		"expires": map[string]any{
			"@id":   "sec:expiration",
			"@type": "xsd:dateTime",
		},
		"initializationVector": "sec:initializationVector",
		"member": map[string]any{
			"@id":   "schema:member",
			"@type": "@id",
		},
		"memberOf": map[string]any{
			"@id":   "schema:memberOf",
			"@type": "@id",
		},
		"nonce":                  "sec:nonce",
		"normalizationAlgorithm": "sec:normalizationAlgorithm",
		"owner": map[string]any{
			"@id":   "sec:owner",
			"@type": "@id",
		},
		"password": "sec:password",
		"privateKey": map[string]any{
			"@id":   "sec:privateKey",
			"@type": "@id",
		},
		"privateKeyPem": "sec:privateKeyPem",
		"publicKey": map[string]any{
			"@id":   "sec:publicKey",
			"@type": "@id",
		},
		"publicKeyPem": "sec:publicKeyPem",
		"publicKeyService": map[string]any{
			"@id":   "sec:publicKeyService",
			"@type": "@id",
		},
		"revoked": map[string]any{
			"@id":   "sec:revoked",
			"@type": "xsd:dateTime",
		},
		"signature":               "sec:signature",
		"signatureAlgorithm":      "sec:signatureAlgorithm",
		"signatureValue":          "sec:signatureValue",
		"CryptographicKey":        "sec:Key",
		"EncryptedMessage":        "sec:EncryptedMessage",
		"GraphSignature2012":      "sec:GraphSignature2012",
		"LinkedDataSignature2015": "sec:LinkedDataSignature2015",
		"accessControl": map[string]any{
			"@id":   "perm:accessControl",
			"@type": "@id",
		},
		"writePermission": map[string]any{
			"@id":   "perm:writePermission",
			"@type": "@id",
		},
	},
}

var preloadedSecurityV1 = map[string]any{
	"@context": map[string]any{
		"id":                        "@id",
		"type":                      "@type",
		"dc":                        "http://purl.org/dc/terms/",
		"sec":                       "https://w3id.org/security#",
		"xsd":                       "http://www.w3.org/2001/XMLSchema#",
		"EcdsaKoblitzSignature2016": "sec:EcdsaKoblitzSignature2016",
		"Ed25519Signature2018":      "sec:Ed25519Signature2018",
		"EncryptedMessage":          "sec:EncryptedMessage",
		"GraphSignature2012":        "sec:GraphSignature2012",
		"LinkedDataSignature2015":   "sec:LinkedDataSignature2015",
		"LinkedDataSignature2016":   "sec:LinkedDataSignature2016",
		"CryptographicKey":          "sec:Key",
		"authenticationTag":         "sec:authenticationTag",
		"canonicalizationAlgorithm": "sec:canonicalizationAlgorithm",
		"cipherAlgorithm":           "sec:cipherAlgorithm",
		"cipherData":                "sec:cipherData",
		"cipherKey":                 "sec:cipherKey",
		"created": map[string]any{
			"@id":   "dc:created",
			"@type": "xsd:dateTime",
		},
		"creator": map[string]any{
			"@id":   "dc:creator",
			"@type": "@id",
		},
		"digestAlgorithm": "sec:digestAlgorithm",
		"digestValue":     "sec:digestValue",
		"domain":          "sec:domain",
		"encryptionKey":   "sec:encryptionKey",
		"expiration": map[string]any{
			"@id":   "sec:expiration",
			"@type": "xsd:dateTime",
		},
		"expires": map[string]any{
			"@id":   "sec:expiration",
			"@type": "xsd:dateTime",
		},
		"initializationVector":   "sec:initializationVector",
		"iterationCount":         "sec:iterationCount",
		"nonce":                  "sec:nonce",
		"normalizationAlgorithm": "sec:normalizationAlgorithm",
		"owner": map[string]any{
			"@id":   "sec:owner",
			"@type": "@id",
		},
		"password": "sec:password",
		"privateKey": map[string]any{
			"@id":   "sec:privateKey",
			"@type": "@id",
		},
		"privateKeyPem": "sec:privateKeyPem",
		"publicKey": map[string]any{
			"@id":   "sec:publicKey",
			"@type": "@id",
		},
		"publicKeyBase58": "sec:publicKeyBase58",
		"publicKeyPem":    "sec:publicKeyPem",
		"publicKeyWif":    "sec:publicKeyWif",
		"publicKeyService": map[string]any{
			"@id":   "sec:publicKeyService",
			"@type": "@id",
		},
		"revoked": map[string]any{
			"@id":   "sec:revoked",
			"@type": "xsd:dateTime",
		},
		"salt":               "sec:salt",
		"signature":          "sec:signature",
		"signatureAlgorithm": "sec:signingAlgorithm",
		"signatureValue":     "sec:signatureValue",
	},
}

var preloadedActivityStreams = map[string]any{
	"@context": map[string]any{
		"@vocab":                "_:",
		"xsd":                   "http://www.w3.org/2001/XMLSchema#",
		"as":                    "https://www.w3.org/ns/activitystreams#",
		"ldp":                   "http://www.w3.org/ns/ldp#",
		"vcard":                 "http://www.w3.org/2006/vcard/ns#",
		"id":                    "@id",
		"type":                  "@type",
		"Accept":                "as:Accept",
		"Activity":              "as:Activity",
		"IntransitiveActivity":  "as:IntransitiveActivity",
		"Add":                   "as:Add",
		"Announce":              "as:Announce",
		"Application":           "as:Application",
		"Arrive":                "as:Arrive",
		"Article":               "as:Article",
		"Audio":                 "as:Audio",
		"Block":                 "as:Block",
		"Collection":            "as:Collection",
		"CollectionPage":        "as:CollectionPage",
		"Relationship":          "as:Relationship",
		"Create":                "as:Create",
		"Delete":                "as:Delete",
		"Dislike":               "as:Dislike",
		"Document":              "as:Document",
		"Event":                 "as:Event",
		"Follow":                "as:Follow",
		"Flag":                  "as:Flag",
		"Group":                 "as:Group",
		"Ignore":                "as:Ignore",
		"Image":                 "as:Image",
		"Invite":                "as:Invite",
		"Join":                  "as:Join",
		"Leave":                 "as:Leave",
		"Like":                  "as:Like",
		"Link":                  "as:Link",
		"Mention":               "as:Mention",
		"Note":                  "as:Note",
		"Object":                "as:Object",
		"Offer":                 "as:Offer",
		"OrderedCollection":     "as:OrderedCollection",
		"OrderedCollectionPage": "as:OrderedCollectionPage",
		"Organization":          "as:Organization",
		"Page":                  "as:Page",
		"Person":                "as:Person",
		"Place":                 "as:Place",
		"Profile":               "as:Profile",
		"Question":              "as:Question",
		"Reject":                "as:Reject",
		"Remove":                "as:Remove",
		"Service":               "as:Service",
		"TentativeAccept":       "as:TentativeAccept",
		"TentativeReject":       "as:TentativeReject",
		"Tombstone":             "as:Tombstone",
		"Undo":                  "as:Undo",
		"Update":                "as:Update",
		"Video":                 "as:Video",
		"View":                  "as:View",
		"Listen":                "as:Listen",
		"Read":                  "as:Read",
		"Move":                  "as:Move",
		"Travel":                "as:Travel",
		"IsFollowing":           "as:IsFollowing",
		"IsFollowedBy":          "as:IsFollowedBy",
		"IsContact":             "as:IsContact",
		"IsMember":              "as:IsMember",
		"subject": map[string]any{
			"@id":   "as:subject",
			"@type": "@id",
		},
		"relationship": map[string]any{
			"@id":   "as:relationship",
			"@type": "@id",
		},
		"actor": map[string]any{
			"@id":   "as:actor",
			"@type": "@id",
		},
		"attributedTo": map[string]any{
			"@id":   "as:attributedTo",
			"@type": "@id",
		},
		"attachment": map[string]any{
			"@id":   "as:attachment",
			"@type": "@id",
		},
		"bcc": map[string]any{
			"@id":   "as:bcc",
			"@type": "@id",
		},
		"bto": map[string]any{
			"@id":   "as:bto",
			"@type": "@id",
		},
		"cc": map[string]any{
			"@id":   "as:cc",
			"@type": "@id",
		},
		"context": map[string]any{
			"@id":   "as:context",
			"@type": "@id",
		},
		"current": map[string]any{
			"@id":   "as:current",
			"@type": "@id",
		},
		"first": map[string]any{
			"@id":   "as:first",
			"@type": "@id",
		},
		"generator": map[string]any{
			"@id":   "as:generator",
			"@type": "@id",
		},
		"icon": map[string]any{
			"@id":   "as:icon",
			"@type": "@id",
		},
		"image": map[string]any{
			"@id":   "as:image",
			"@type": "@id",
		},
		"inReplyTo": map[string]any{
			"@id":   "as:inReplyTo",
			"@type": "@id",
		},
		"items": map[string]any{
			"@id":   "as:items",
			"@type": "@id",
		},
		"instrument": map[string]any{
			"@id":   "as:instrument",
			"@type": "@id",
		},
		"orderedItems": map[string]any{
			"@id":        "as:items",
			"@type":      "@id",
			"@container": "@list",
		},
		"last": map[string]any{
			"@id":   "as:last",
			"@type": "@id",
		},
		"location": map[string]any{
			"@id":   "as:location",
			"@type": "@id",
		},
		"next": map[string]any{
			"@id":   "as:next",
			"@type": "@id",
		},
		"object": map[string]any{
			"@id":   "as:object",
			"@type": "@id",
		},
		"oneOf": map[string]any{
			"@id":   "as:oneOf",
			"@type": "@id",
		},
		"anyOf": map[string]any{
			"@id":   "as:anyOf",
			"@type": "@id",
		},
		"closed": map[string]any{
			"@id":   "as:closed",
			"@type": "xsd:dateTime",
		},
		"origin": map[string]any{
			"@id":   "as:origin",
			"@type": "@id",
		},
		"accuracy": map[string]any{
			"@id":   "as:accuracy",
			"@type": "xsd:float",
		},
		"prev": map[string]any{
			"@id":   "as:prev",
			"@type": "@id",
		},
		"preview": map[string]any{
			"@id":   "as:preview",
			"@type": "@id",
		},
		"replies": map[string]any{
			"@id":   "as:replies",
			"@type": "@id",
		},
		"result": map[string]any{
			"@id":   "as:result",
			"@type": "@id",
		},
		"audience": map[string]any{
			"@id":   "as:audience",
			"@type": "@id",
		},
		"partOf": map[string]any{
			"@id":   "as:partOf",
			"@type": "@id",
		},
		"tag": map[string]any{
			"@id":   "as:tag",
			"@type": "@id",
		},
		"target": map[string]any{
			"@id":   "as:target",
			"@type": "@id",
		},
		"to": map[string]any{
			"@id":   "as:to",
			"@type": "@id",
		},
		"url": map[string]any{
			"@id":   "as:url",
			"@type": "@id",
		},
		"altitude": map[string]any{
			"@id":   "as:altitude",
			"@type": "xsd:float",
		},
		"content": "as:content",
		"contentMap": map[string]any{
			"@id":        "as:content",
			"@container": "@language",
		},
		"name": "as:name",
		"nameMap": map[string]any{
			"@id":        "as:name",
			"@container": "@language",
		},
		"duration": map[string]any{
			"@id":   "as:duration",
			"@type": "xsd:duration",
		},
		"endTime": map[string]any{
			"@id":   "as:endTime",
			"@type": "xsd:dateTime",
		},
		"height": map[string]any{
			"@id":   "as:height",
			"@type": "xsd:nonNegativeInteger",
		},
		"href": map[string]any{
			"@id":   "as:href",
			"@type": "@id",
		},
		"hreflang": "as:hreflang",
		"latitude": map[string]any{
			"@id":   "as:latitude",
			"@type": "xsd:float",
		},
		"longitude": map[string]any{
			"@id":   "as:longitude",
			"@type": "xsd:float",
		},
		"mediaType": "as:mediaType",
		"published": map[string]any{
			"@id":   "as:published",
			"@type": "xsd:dateTime",
		},
		"radius": map[string]any{
			"@id":   "as:radius",
			"@type": "xsd:float",
		},
		"rel": "as:rel",
		"startIndex": map[string]any{
			"@id":   "as:startIndex",
			"@type": "xsd:nonNegativeInteger",
		},
		"startTime": map[string]any{
			"@id":   "as:startTime",
			"@type": "xsd:dateTime",
		},
		"summary": "as:summary",
		"summaryMap": map[string]any{
			"@id":        "as:summary",
			"@container": "@language",
		},
		"totalItems": map[string]any{
			"@id":   "as:totalItems",
			"@type": "xsd:nonNegativeInteger",
		},
		"units": "as:units",
		"updated": map[string]any{
			"@id":   "as:updated",
			"@type": "xsd:dateTime",
		},
		"width": map[string]any{
			"@id":   "as:width",
			"@type": "xsd:nonNegativeInteger",
		},
		"describes": map[string]any{
			"@id":   "as:describes",
			"@type": "@id",
		},
		"formerType": map[string]any{
			"@id":   "as:formerType",
			"@type": "@id",
		},
		"deleted": map[string]any{
			"@id":   "as:deleted",
			"@type": "xsd:dateTime",
		},
		"inbox": map[string]any{
			"@id":   "ldp:inbox",
			"@type": "@id",
		},
		"outbox": map[string]any{
			"@id":   "as:outbox",
			"@type": "@id",
		},
		"following": map[string]any{
			"@id":   "as:following",
			"@type": "@id",
		},
		"followers": map[string]any{
			"@id":   "as:followers",
			"@type": "@id",
		},
		"streams": map[string]any{
			"@id":   "as:streams",
			"@type": "@id",
		},
		"preferredUsername": "as:preferredUsername",
		"endpoints": map[string]any{
			"@id":   "as:endpoints",
			"@type": "@id",
		},
		"uploadMedia": map[string]any{
			"@id":   "as:uploadMedia",
			"@type": "@id",
		},
		"proxyUrl": map[string]any{
			"@id":   "as:proxyUrl",
			"@type": "@id",
		},
		"liked": map[string]any{
			"@id":   "as:liked",
			"@type": "@id",
		},
		"oauthAuthorizationEndpoint": map[string]any{
			"@id":   "as:oauthAuthorizationEndpoint",
			"@type": "@id",
		},
		"oauthTokenEndpoint": map[string]any{
			"@id":   "as:oauthTokenEndpoint",
			"@type": "@id",
		},
		"provideClientKey": map[string]any{
			"@id":   "as:provideClientKey",
			"@type": "@id",
		},
		"signClientKey": map[string]any{
			"@id":   "as:signClientKey",
			"@type": "@id",
		},
		"sharedInbox": map[string]any{
			"@id":   "as:sharedInbox",
			"@type": "@id",
		},
		"Public": map[string]any{
			"@id":   "as:Public",
			"@type": "@id",
		},
		"source": "as:source",
		"likes": map[string]any{
			"@id":   "as:likes",
			"@type": "@id",
		},
		"shares": map[string]any{
			"@id":   "as:shares",
			"@type": "@id",
		},
		"alsoKnownAs": map[string]any{
			"@id":   "as:alsoKnownAs",
			"@type": "@id",
		},
	},
}
