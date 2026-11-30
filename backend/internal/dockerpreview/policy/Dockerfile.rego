package docker

default allow := false

allowed_images := {
	"docker.io/library/alpine",
	"docker.io/library/debian",
	"docker.io/library/golang",
	"docker.io/library/nginx",
	"docker.io/library/node",
	"docker.io/library/python",
}

allowed_hosts := {
	"registry.npmjs.org",
	"pypi.org",
	"files.pythonhosted.org",
	"proxy.golang.org",
	"sum.golang.org",
}

allow if input.local

allow if {
	input.image.fullRepo in allowed_images
}

allow if {
	input.http.schema == "https"
	input.http.host in allowed_hosts
}

allow if {
	input.http.schema == "https"
	input.http.host == "storage.googleapis.com"
	startswith(input.http.path, "/proxy-golang-org-prod/")
}

decision := {
	"allow": allow,
	"caps": {"exec.proxy": true},
}
