CREATE TABLE products (
    id    INT PRIMARY KEY,
    name  TEXT NOT NULL,
    stock INT NOT NULL
);

INSERT INTO products (id, name, stock) VALUES
    (1, 'keyboard', 100),
    (2, 'mouse',    50),
    (3, 'monitor',  10),
    (4, 'webcam',   0),
    (5, 'headset',  25);
