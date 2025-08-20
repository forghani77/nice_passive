# nice_passive

`nice_passive` is a command-line tool designed for passive URL collection from a list of domains. It leverages popular open-source tools `gau` (Get All URLs) and `waybackurls` to gather historical and current URLs associated with the target domains.

## Features

- **Passive URL Collection**: Utilizes `gau` and `waybackurls` to fetch URLs from various sources like the Wayback Machine, Common Crawl, and more.
- **Static Asset Filtering**: Automatically filters out URLs pointing to common static assets (e.g., images, CSS, JavaScript, fonts, videos, documents) to focus on more relevant web pages.
- **Concurrency**: Supports concurrent processing of multiple domains, significantly speeding up the collection process.
- **Input Flexibility**: Accepts domains as input via standard input (stdin) or from a specified file.
- **Unique Output**: Ensures that the final output file (`urls.txt`) contains only unique URLs.
- **Progress Bar**: Displays a progress bar to indicate the status of the scanning process.

## Usage

### Installation

Before using `nice_passive`, ensure you have `gau` and `waybackurls` installed and available in your system's PATH.

- **gau**: [https://github.com/lc/gau](https://github.com/lc/gau)
- **waybackurls**: [https://github.com/tomnomnom/waybackurls](https://github.com/tomnomnom/waybackurls)

To install `nice_passive`, you can use `go install`:

```bash
go install
```

### Running `nice_passive`

You can provide domains in several ways:

1.  **From a single domain as a command-line argument:**
    ```bash
    nice_passive example.com
    ```

2.  **From a file containing a list of domains (one per line):**
    ```bash
    nice_passive domains.txt
    ```

3.  **Piping domains from another command (e.g., `cat`):**
    ```bash
    cat domains.txt | nice_passive
    ```

### Options

-   `-c <concurrency>`: Specifies the number of concurrent workers to use for scanning domains. The default value is 10.
    ```bash
    nice_passive -c 20 domains.txt
    ```

### Output

All collected and filtered URLs will be saved to `urls.txt` in the current working directory.

## Example

```bash
# Scan a single domain with default concurrency
nice_passive example.com

# Scan multiple domains from a file with 50 concurrent workers
nice_passive -c 50 my_domains.txt

# Pipe domains from a subdomain enumeration tool and collect URLs
subfinder -d example.com | nice_passive
```
