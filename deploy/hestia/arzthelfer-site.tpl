#=========================================================================#
# Arzthelfer AI: HestiaCP nginx proxy template (repo: deploy/hestia/)      #
# Installed by deploy/hestia/install-site.sh. Edit in the repo, not on server. #
#=========================================================================#

# Plain HTTP: only Let's Encrypt challenges (Hestia includes) and a redirect to HTTPS.
server {
	listen      %ip%:%proxy_port%;
	server_name %domain_idn% %alias_idn%;
	server_tokens off;
	access_log  /var/log/%web_system%/domains/%domain%.log combined;
	error_log   /var/log/%web_system%/domains/%domain%.error.log error;

	include %home%/%user%/conf/web/%domain%/nginx.forcessl.conf*;

	location / {
		return 301 https://%domain_idn%$request_uri;
	}

	include %home%/%user%/conf/web/%domain%/nginx.conf_*;
}
