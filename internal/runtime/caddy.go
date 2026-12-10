package runtime

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

func q(s string) string { return strconv.Quote(s) }

// Caddyfile only contains validated origins and quoted configuration values.
// The machine branch is deliberately first, so a supplied bad key cannot fall
// back to the privilege of an existing browser cookie.
func Caddyfile(state string, c Config, signing string) (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	if len(signing) != 64 || strings.ContainsAny(signing, "{}\r\n\"") {
		return "", fmt.Errorf("invalid signing key")
	}
	socket, _ := Paths(state)
	u, _ := url.Parse(c.Origin)
	var federation, enabled, transforms string
	if f := c.Federation; f != nil {
		federation = fmt.Sprintf("oauth identity provider external {\n driver %s\n realm external\n client_id %s\n client_secret {env.LEMONGATE_OAUTH_SECRET}\n base_auth_url %s\n", "generic", q(f.ClientID), q(strings.TrimSuffix(f.Issuer, "/")))
		if f.Driver == "generic" || f.Driver == "gitlab" {
			federation += " metadata_url " + q(strings.TrimSuffix(f.Issuer, "/")+"/.well-known/openid-configuration") + "\n scopes openid email profile\n"
		}
		federation += "}\n"
		enabled = "enable identity provider external\n"
		// Only local identities retain their native administrative roles. An
		// upstream role named authp/admin must not bypass subject admission.
		transforms = "transform user {\n no exact match origin local\n action delete roles\n}\n"
		for _, subject := range f.AllowedSubjects {
			transforms += "transform user {\n match origin external\n match sub " + q(subject) + "\n action add role authp/user\n action add role lemongate/admin\n}\n"
		}
	}
	template := `{
 admin off
 persist_config off
 auto_https disable_redirects
 skip_install_trust
 servers {
  max_header_size 8KB
 }
 security {
  state {
   directory %s
  }
  local identity store localdb {
   realm local
   path %s
  }
  %s
  authentication portal lemongate {
   crypto default token lifetime 300
   crypto key sign-verify %s
   enable identity store localdb
   %s
   cookie path /
   cookie same site lax
   cookie insecure disabled
   cookie guess domain disabled
   ui {
    links {
     "Open Lemonade" "/" icon "las la-lemon"
    }
   }
   %s
  }
  authorization policy browser {
   set auth url %s
   set token sources cookie
   crypto key verify %s
   allow roles authp/admin lemongate/admin
  }
  authorization policy browser_api {
   set token sources cookie
   crypto key verify %s
   allow roles authp/admin lemongate/admin
   disable auth redirect
  }
 }
}
%s {
 %s
 handle_errors {
  header Content-Type application/json
  respond "{\"error\":\"request denied\"}" {err.status_code}
 }
 route {
  request_header -X-Lemongate-Mode
  request_header -X-Forwarded-User
  request_header -X-Auth-User
  @machine header Authorization *
  handle @machine {
   request_header X-Lemongate-Mode api
   reverse_proxy %s
  }
  handle /auth/* {
   route {
   @unused_portal_path not path /auth/ /auth/login /auth/logout /auth/portal /auth/whoami /auth/sandbox/* /auth/assets/* /auth/oauth2/* /auth/provider/* /auth/favicon*
   respond @unused_portal_path "Portal application not enabled" 403
   @unsupported_auth_type {
    method POST PUT PATCH
    not header_regexp Content-Type "(?i)^(application/json|application/x-www-form-urlencoded)(; *charset=[A-Za-z0-9_-]+)?$"
   }
   header @unsupported_auth_type Content-Type application/json
   respond @unsupported_auth_type "{\"error\":\"unsupported authentication content type\"}" 415
   request_body {
    max_size 65536
   }
   authenticate with lemongate at /auth
   }
  }
  @api {
   path /v1/* /v0/* /api/* /internal/* /mcp /mcp/* /logs/* /spans/* /metrics
  }
  handle @api {
   @no_cookie not header Cookie *
   handle @no_cookie {
    request_header X-Lemongate-Mode api
    reverse_proxy %s
   }
   handle {
    request_header Accept application/json
    authorize with browser_api
    request_header X-Lemongate-Mode browser
    reverse_proxy %s
   }
  }
  handle {
   authorize with browser
   request_header X-Lemongate-Mode browser
   reverse_proxy %s
  }
 }
}
`
	tls := "tls internal"
	address := c.Origin
	if c.TLS == "acme" {
		tls = ""
	}
	if c.TLS == "external" {
		address = "http://" + net.JoinHostPort(u.Hostname(), "8080")
		tls = "bind 127.0.0.1"
	}
	if c.TLS != "external" {
		if ip := net.ParseIP(u.Hostname()); u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()) {
			tls += "\n bind " + u.Hostname()
		}
	}
	upstream := "unix/" + socket
	return fmt.Sprintf(template, q(filepath.Join(state, "auth-runtime")), q(filepath.Join(state, "users.json")), federation, q(signing), enabled, transforms, q(c.Origin+"/auth/"), q(signing), q(signing), address, tls, q(upstream), q(upstream), q(upstream), q(upstream)), nil
}
