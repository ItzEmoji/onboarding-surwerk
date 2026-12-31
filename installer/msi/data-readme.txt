Surrwerk Tickets keeps its configuration, keys and logs in this folder. The tickets are in the MySQL database that
config.toml names.

If you find this folder after uninstalling, somebody has chosen to keep the data. Without config.toml, the passwords
stored in the database can no longer be decrypted, so keep a copy of it.

To use the data again, install Surrwerk Tickets again. To remove it, run install.ps1 from the release page and choose
"Uninstall":

    https://github.com/ItzEmoji/onboarding-surwerk/releases
