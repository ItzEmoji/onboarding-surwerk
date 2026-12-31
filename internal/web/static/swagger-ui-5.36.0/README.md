# Swagger UI 5.36.0

From the npm package [`swagger-ui-dist`](https://www.npmjs.com/package/swagger-ui-dist), Apache License 2.0. It shows `/api/docs`. The
files are part of the program, because the server may have no internet access.

Changed by this project:

- `swagger-ui.css`: pictures inside the file (`url(data:…)`) are replaced by `none`, because the Content Security Policy of the program
  blocks them. Our own colours are in `apidocs.css`.
- Both files: the reference to the source map is removed.
- `LICENSE`: the licences of the included libraries are added.

For a new version, download the package, repeat these steps in a folder with the new number, and change the path in
`internal/web/templates/apidocs.html` and `tools/notices/main.go`. Then run `go generate ./internal/about`.
