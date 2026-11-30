package docker

test_local_allowed if {
	decision.allow with input as {"local": {}}
}

test_approved_image if {
	decision.allow with input as {"image": {"fullRepo": "docker.io/library/node"}}
}

test_unapproved_image_denied if {
	not decision.allow with input as {"image": {"fullRepo": "docker.io/other/node"}}
}

test_npm_https_allowed if {
	decision.allow with input as {"http": {"schema": "https", "host": "registry.npmjs.org"}}
}

test_http_denied if {
	not decision.allow with input as {"http": {"schema": "http", "host": "registry.npmjs.org"}}
}

test_unapproved_host_denied if {
	not decision.allow with input as {"http": {"schema": "https", "host": "example.com"}}
}

test_git_denied if {
	not decision.allow with input as {"git": {"host": "github.com"}}
}

test_proxy_is_required if {
	decision.caps["exec.proxy"] with input as {"local": {}}
}
