use std::collections::HashMap;

#[derive(Debug)]
pub struct DirectoryError;

pub trait PhoneBook: Send + Sync {
    fn workspace_for_phone(&self, phone: &str) -> Result<Option<String>, DirectoryError>;
}

#[derive(Clone, Default)]
pub struct MapBook {
    pub rows: HashMap<String, String>,
}

impl MapBook {
    pub fn new() -> Self {
        Self {
            rows: HashMap::new(),
        }
    }

    pub fn insert(&mut self, phone: impl Into<String>, workspace: impl Into<String>) {
        self.rows.insert(phone.into(), workspace.into());
    }
}

impl PhoneBook for MapBook {
    fn workspace_for_phone(&self, phone: &str) -> Result<Option<String>, DirectoryError> {
        Ok(self.rows.get(phone).cloned())
    }
}

pub struct PostgresBook {
    pub url: String,
}

impl PhoneBook for PostgresBook {
    fn workspace_for_phone(&self, phone: &str) -> Result<Option<String>, DirectoryError> {
        let mut client =
            postgres::Client::connect(&self.url, postgres::NoTls).map_err(|_| DirectoryError)?;
        let row = client
            .query_opt(
                "SELECT workspace_id::text FROM app.workspace_for_phone($1)",
                &[&phone],
            )
            .map_err(|_| DirectoryError)?;
        Ok(row.map(|row| row.get(0)))
    }
}

pub fn from_env() -> Box<dyn PhoneBook> {
    match std::env::var("DATABASE_URL") {
        Ok(url) if !url.is_empty() => Box::new(PostgresBook { url }),
        _ => Box::new(MapBook::new()),
    }
}
