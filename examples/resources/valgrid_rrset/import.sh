# By zone ID, name and type ("@" is the zone apex):
terraform import valgrid_rrset.www 0193b7e4-6f1a-7c2e-9d4b-5a6c7d8e9f04/www/A

# Or by zone ID and RRSet ID:
terraform import valgrid_rrset.www 0193b7e4-6f1a-7c2e-9d4b-5a6c7d8e9f04/0193b7e4-6f1a-7c2e-9d4b-5a6c7d8e9f05
