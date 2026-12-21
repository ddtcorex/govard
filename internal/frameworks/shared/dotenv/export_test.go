package dotenv

// ParseDatabaseURLForTest exposes the .env URL boundary for tests.
func ParseDatabaseURLForTest(raw string) (DatabaseInfo, error) {
	return parseDatabaseURL(raw)
}

// ResolveDatabaseInfoForTest exposes the precedence rules for tests.
func ResolveDatabaseInfoForTest(
	databaseURL string,
	databaseHost string,
	databasePort string,
	databaseUser string,
	databasePassword string,
	databaseName string,
	dbHost string,
	dbPort string,
	dbName string,
	dbDatabase string,
	dbUser string,
	dbUsername string,
	dbPassword string,
) (DatabaseInfo, error) {
	return resolveDatabaseInfo(databaseProbePayload{
		DatabaseURL:      databaseURL,
		DatabaseHost:     databaseHost,
		DatabasePort:     databasePort,
		DatabaseUser:     databaseUser,
		DatabasePassword: databasePassword,
		DatabaseName:     databaseName,
		DBHost:           dbHost,
		DBPort:           dbPort,
		DBName:           dbName,
		DBDatabase:       dbDatabase,
		DBUser:           dbUser,
		DBUsername:       dbUsername,
		DBPassword:       dbPassword,
	})
}
