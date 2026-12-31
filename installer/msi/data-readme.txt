Surrwerk Tickets keeps its configuration, keys and logs in this folder. The tickets are in the MySQL database that
config.toml names.

Uninstalling the program keeps this folder and the database. Without config.toml, the passwords stored in the
database can no longer be decrypted, so keep a copy of it.

To remove the program with everything it has created, run install.ps1 from the release page, choose "Uninstall" and then
"everything including the data":

    https://github.com/ItzEmoji/onboarding-surwerk/releases
